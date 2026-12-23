package assets

// DefaultPort is the port an SSH server listens on unless told otherwise.
const DefaultPort = 22

// FileProtocol is how a host's Files panes reach its files.
type FileProtocol string

const (
	// FileAuto speaks SFTP, and the shell and scp where the server has
	// no SFTP.
	FileAuto FileProtocol = ""
	// FileSFTP speaks SFTP only.
	FileSFTP FileProtocol = "sftp"
	// FileSCP moves files with the shell and scp, whether or not the
	// server has SFTP.
	FileSCP FileProtocol = "scp"
)
