package service

type DriveFile struct {
	ID       string `json:"ID"`
	Name     string `json:"Name"`
	MimeType string `json:"MimeType"`
	Path     string `json:"Path"`
	ModTime  string `json:"ModTime"`
	Size     int64  `json:"Size"`
	IsDir    bool   `json:"IsDir"`
}
