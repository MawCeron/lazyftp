package shared

type TransferDirection int

const (
	DirectionUpload TransferDirection = iota
	DirectionDownload
)

type TransferStatus int

const (
	StatusInProgress TransferStatus = iota
	StatusDone
	StatusError
	StatusCancelled
	StatusQueued
)

type Transfer struct {
	ID        int64
	Filename  string
	Total     int64
	Current   int64
	Direction TransferDirection
	Status    TransferStatus
}

func (t Transfer) Progress() float64 {
	if t.Total == 0 {
		return 0
	}
	return float64(t.Current) / float64(t.Total)
}

type TransferStartMsg struct {
	Transfer Transfer
}

type TransferProgressMsg struct {
	ID       int64
	Filename string
	Current  int64
}

type TransferErrorMsg struct {
	ID       int64
	Filename string
	Err      error
}

type TransferCancelledMsg struct {
	ID       int64
	Filename string
}

type LogLevel int

const (
	LogInfo LogLevel = iota
	LogSuccess
	LogError
	// LogVerbose is what --verbose adds: protocol traffic, never an outcome.
	LogVerbose
)

type LogMsg struct {
	Message string
	Level   LogLevel
}

type TransferDoneMsg struct {
	ID       int64
	Filename string
}
