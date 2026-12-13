package handler

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/kssrf98-code/go-samurai-store/backend/internal/database"
)

// --- 1. 型定義（struct） ---

// お気に入り追加リクエストの構造体
type AddFavoriteRequest struct {
	ProductID int `json:"productId" binding:"required"`
}

// お気に入り状態レスポンスの構造体
type FavoriteStatusResponse struct {
	IsFavorite bool `json:"isFavorite"`
}

// --- 2. ハンドラ定義 ---

// お気に入り商品一覧を取得する関数（GET /api/favorites）
func ListFavoritesHandler(c *gin.Context) {
	// HTTPリクエストのコンテキストからユーザー情報を取得する
	userClaims, exists := c.Get("user")
	if !exists {
		log.Println("ListFavoritesHandler: ユーザー情報がコンテキストにありません")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
		return
	}
	claims, ok := userClaims.(*JWTCustomClaims) // auth.goファイルで定義した型
	if !ok {
		log.Println("ListFavoritesHandler: ユーザー情報の型アサーションに失敗しました")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	userID := claims.UserID

	// データベース接続を取得する
	db := database.GetDB()

	// favoritesテーブルとproductsテーブルを結合して必要な情報を取得する
	query := `
		SELECT
			p.id, p.name, p.price, p.image_url
		FROM favorites AS f
		JOIN products AS p ON f.product_id = p.id
		WHERE f.user_id = ?
		ORDER BY f.created_at DESC
	`
	rows, err := db.Query(query, userID)
	if err != nil {
		log.Printf("お気に入り一覧取得エラー (UserID=%d): %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}
	defer rows.Close()

	// お気に入り商品一覧を格納するスライス
	favorites := []ProductListItem{} // product.goファイルで定義した型

	// SQL文の実行結果をスキャンする
	for rows.Next() {
		var p ProductListItem
		var imageUrl sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &p.Price, &imageUrl); err != nil {
			log.Printf("お気に入りデータスキャンエラー (UserID=%d): %v", userID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
			return
		}
		if imageUrl.Valid {
			p.ImageURL = &imageUrl.String
		}
		favorites = append(favorites, p)
	}
	if err = rows.Err(); err != nil {
		log.Printf("お気に入りデータ取得中の行エラー (UserID=%d): %v", userID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
		return
	}

	// JSONとしてレスポンスを返す
	c.JSON(http.StatusOK, favorites)
}

// 商品をお気に入りに追加する関数（POST /api/favorites）
func AddFavoriteHandler(c *gin.Context) {
	value, exists := c.Get("user")
    if !exists {
        c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
        return
    }
    claims, ok := value.(*JWTCustomClaims)
    if !ok {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
        return
    }

    var req AddFavoriteRequest
    if err := c.ShouldBindJSON(&req); err != nil || req.ProductID < 1 {
        c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
        return
    }

    // UNIQUE制約により、同じ商品を再登録しても重複しない
    _, err := database.GetDB().Exec(
        "INSERT IGNORE INTO favorites (user_id, product_id) VALUES (?, ?)",
        claims.UserID, req.ProductID,
    )
    if err != nil {
        log.Printf("お気に入り登録エラー: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "お気に入りの登録に失敗しました"})
        return
    }
    c.JSON(http.StatusOK, gin.H{"message": "お気に入りに登録しました"})
}

// 特定の商品がお気に入り登録されているか確認する関数（GET /api/favorites/:productId）
func GetFavoriteStatusHandler(c *gin.Context) {
	value, exists := c.Get("user")
    if !exists {
        c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
        return
    }
    claims, ok := value.(*JWTCustomClaims)
    if !ok {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
        return
    }

    productID, err := strconv.Atoi(c.Param("productId"))
    if err != nil || productID < 1 {
        c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
        return
    }

    var count int
    err = database.GetDB().QueryRow(
        "SELECT COUNT(*) FROM favorites WHERE user_id = ? AND product_id = ?",
        claims.UserID, productID,
    ).Scan(&count)
    if err != nil {
        log.Printf("お気に入り状態取得エラー: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
        return
    }
    c.JSON(http.StatusOK, FavoriteStatusResponse{IsFavorite: count > 0})

}

// 商品をお気に入りから削除する関数（DELETE /api/favorites/:productId）
func RemoveFavoriteHandler(c *gin.Context) {
	value, exists := c.Get("user")
    if !exists {
        c.JSON(http.StatusUnauthorized, gin.H{"error": "認証が必要です"})
        return
    }
    claims, ok := value.(*JWTCustomClaims)
    if !ok {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "サーバーエラーが発生しました"})
        return
    }

    productID, err := strconv.Atoi(c.Param("productId"))
    if err != nil || productID < 1 {
        c.JSON(http.StatusBadRequest, gin.H{"error": "商品IDが不正です"})
        return
    }

    _, err = database.GetDB().Exec(
        "DELETE FROM favorites WHERE user_id = ? AND product_id = ?",
        claims.UserID, productID,
    )
    if err != nil {
        log.Printf("お気に入り削除エラー: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{"error": "お気に入りの削除に失敗しました"})
        return
    }
    c.JSON(http.StatusOK, gin.H{"message": "お気に入りを解除しました"})
}