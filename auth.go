package main

import "context"

type authContextKey string

const userIDKey authContextKey = "user_id"

func GetUserID(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDKey).(string)
	return userID, ok
}
