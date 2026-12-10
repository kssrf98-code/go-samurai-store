package handler

import (
	"database/sql"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kssrf98-code/go-samurai-store/backend/internal/database"
)

// --- 1. 型定義（struct） ---

// レビュー表示用の構造体
type ReviewData struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	UserID    int       `json:"user_id"`
	Score     int       `json:"score"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UserName  string    `json:"user_name"`
}

// レビュー一覧APIのレスポンスの構造体
type ReviewsPageData struct {
	Reviews    []ReviewData `json:"reviews"`
	ReviewAvg  float64      `json:"review_avg"`
	Pagination Pagination   `json:"pagination"`
}

// レビュー投稿リクエストの構造体
type ReviewRequest struct {
	Rating  int    `json:"rating" binding:"required,min=1,max=5"`
	Content string `json:"content" binding:"required"`
}

// 指定された商品IDのレビュー一覧を取得する関数
func GetReviewsHandler(c *gin.Context) {
	productIDStr := c.Param("id")
	productID, err := strconv.Atoi(productIDStr)
	if err != nil {
		log.Printf("不正な商品ID形式です (レビュー取得): %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
		return
	}
	pageStr := c.DefaultQuery("page", "1")
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}
	perPage := 10
	offset := (page - 1) * perPage
	db := database.GetDB()
	var reviews []ReviewData
	var totalItems int
	var reviewAvg sql.NullFloat64
	var reviewsErr, statsErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		query := `
			SELECT r.id, r.product_id, r.user_id, r.score, r.content, r.created_at,
				u.name AS user_name
			FROM reviews AS r
			JOIN users AS u ON r.user_id = u.id
			WHERE r.product_id = ?
			ORDER BY r.created_at DESC
			LIMIT ? OFFSET ?
		`
		rows, err := db.Query(query, productID, perPage, offset)
		if err != nil {
			log.Printf("レビュー一覧取得エラー (ProductID=%d): %v", productID, err)
			reviewsErr = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var r ReviewData
			if err := rows.Scan(&r.ID, &r.ProductID, &r.UserID, &r.Score, &r.Content, &r.CreatedAt, &r.UserName); err != nil {
				log.Printf("レビューデータスキャンエラー (ProductID=%d): %v", productID, err)
				reviewsErr = err
				return
			}
			reviews = append(reviews, r)
		}
		reviewsErr = rows.Err()
	}()
	go func() {
		defer wg.Done()
		query := `SELECT COUNT(*), COALESCE(AVG(score), 0.0) FROM reviews WHERE product_id = ?`
		err := db.QueryRow(query, productID).Scan(&totalItems, &reviewAvg)
		if err != nil {
			log.Printf("レビュー統計取得エラー (ProductID=%d): %v", productID, err)
			statsErr = err
		}
	}()
	wg.Wait()
	if reviewsErr != nil || statsErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	avg := 0.0
	if reviewAvg.Valid {
		avg = reviewAvg.Float64
	}
	avg = math.Round(avg*10) / 10
	totalPages := int(math.Ceil(float64(totalItems) / float64(perPage)))
	pagination := Pagination{CurrentPage: page, PerPage: perPage, TotalItems: totalItems, TotalPages: totalPages}
	response := ReviewsPageData{Reviews: reviews, ReviewAvg: avg, Pagination: pagination}
	c.JSON(http.StatusOK, response)
}

// レビューを新規登録する関数
func CreateReviewHandler(c *gin.Context) {
	productIDStr := c.Param("id")
	productID, err := strconv.Atoi(productIDStr)
	if err != nil {
		log.Printf("不正な商品ID形式です (レビュー投稿): %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
		return
	}
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("CreateReviewHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "レビューの投稿にはログインが必要です"})
		return
	}
	claims, ok := userClaims.(*JWTCustomClaims)
	if !ok {
		log.Println("CreateReviewHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID
	var req ReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("レビュー投稿リクエストのバインドエラー: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "入力内容が正しくありません（評価は1-5, コメント必須）"})
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "コメントを入力してください"})
		return
	}
	db := database.GetDB()
	query := `INSERT INTO reviews (product_id, user_id, score, content) VALUES (?, ?, ?, ?)`
	_, err = db.Exec(query, productID, userID, req.Rating, req.Content)
	if err != nil {
		log.Printf("レビュー登録エラー: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "レビューの投稿に失敗しました"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "レビューを登録しました"})
}
