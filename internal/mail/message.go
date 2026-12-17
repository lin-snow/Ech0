// Package mail is the outbound email mechanism. It delivers one assembled
// Message and knows nothing about notification kinds, templates, or audiences.
package mail

// Address is one named mailbox.
type Address struct {
	Name  string
	Email string
}

// Message is one fully rendered email.
type Message struct {
	From    Address
	To      []Address
	Cc      []Address
	Bcc     []Address
	Subject string
	Text    string
	HTML    string
	Headers map[string]string
}
