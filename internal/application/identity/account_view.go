// Package identity holds the identity use cases.
package identity

// AccountView is what other layers see of an Account.
type AccountView struct {
	ID         int64
	Subject    string
	Name       string
	Email      string
	PictureURL string
}
