package models

import alfakit "github.com/alfasixbh/alfakit-go"

// PanelUser is how AlfaKit's panels show the user.
func (u *User) PanelUser() alfakit.PanelUser {
	return alfakit.PanelUser{Key: u.ID, Name: u.Name, Email: u.Email}
}
