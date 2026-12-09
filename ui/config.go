package ui

// Config contains TUI-specific configuration.
type Config struct {
	ShowAllFiles     bool
	ShowLineNumbers  bool
	Gopath           string `env:"GOPATH"`
	HomeDir          string `env:"HOME"`
	GlamourMaxWidth  uint
	MaxIndent        uint
	GlamourStyle     string `env:"GLAMOUR_STYLE"`
	EnableMouse      bool
	PreserveNewLines bool

	// Working directory or file path
	Path string

	// ImplicitLinks enables glowex's implicit links (design F0).
	ImplicitLinks bool

	// HistorySize caps the pager's back/forward history stops
	// (design B6); values below 1 select the default of 100.
	HistorySize int

	// Resume reopens the previous session on a start with no file
	// argument (design B11); false opens the file browser instead.
	Resume bool

	// StateFile is where the session state is persisted (design
	// B11); empty disables persistence. Set by main, not by the
	// user.
	StateFile string

	// MermaidRenderer is the external mermaid-to-text command
	// (design B14): a path or a name resolved on PATH. Empty
	// disables diagram rendering.
	MermaidRenderer string

	// MermaidCacheDir caches rendered diagrams by content hash
	// (design B14); empty selects the user's cache directory. Set
	// by main.
	MermaidCacheDir string

	// HTMLConverter is the external HTML-to-Markdown command
	// (design B3): a path or a name resolved on PATH, invoked
	// with the page URL as its argument and the HTML on stdin.
	// Empty disables HTML loading (HTML links return to the OS
	// opener); Markdown targets still load.
	HTMLConverter string

	// WebCache selects the remote-document cache (design B3):
	// "disk" (the default) keeps loaded pages on disk in a
	// wget-style layout; "memory" keeps them in memory only.
	WebCache string

	// WebCacheDir is the root of the on-disk web cache (design
	// B3); empty selects the user's cache directory. Set by
	// main.
	WebCacheDir string

	// UserAgent identifies glowex, with its version, to web
	// servers (design B3). Set by main.
	UserAgent string

	// PanStep is the number of columns one horizontal pan moves
	// the text area (design B9); values below 1 select the
	// default of 8.
	PanStep int

	// PanIndicatorRight marks a line that continues past the
	// right edge of the text area (design B9); the default is
	// " >", and an explicitly empty value disables it.
	PanIndicatorRight string

	// PanIndicatorLeft marks a line whose content is cut at the
	// left edge because the view is panned past the line's own
	// leading blank cells (design B9); the default is "< ", and
	// an explicitly empty value disables it.
	PanIndicatorLeft string

	// TocMinMargin is the left-margin width in columns at or
	// above which the table-of-contents panel opens by default
	// in the margin (design B1); values below 1 select the
	// default of 50.
	TocMinMargin int

	// For debugging the UI
	GlamourEnabled bool `env:"GLOW_ENABLE_GLAMOUR" envDefault:"true"`
}
