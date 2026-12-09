package daemon

import "github.com/Zovaris/smithy/apps/cli/internal/surface/api"

// The wire types and client live in apps/cli/internal/surface/api; the aliases keep daemon code short.
type (
	AgentChoice       = api.AgentChoice
	BusStartReq       = api.BusStartReq
	ConnectTestResult = api.ConnectTestResult
	Decision          = api.Decision
	DirList           = api.DirList
	KeyRow            = api.KeyRow
	KitChoice         = api.KitChoice
	LinkIssue         = api.LinkIssue
	LinkURL           = api.LinkURL
	Mail              = api.Mail
	Outcome           = api.Outcome
	Project           = api.Project
	ProjectList       = api.ProjectList
	Known             = api.Known
	Plan              = api.Plan
	PlanFile          = api.PlanFile
	PlanInfo          = api.PlanInfo
	PlanList          = api.PlanList
	PromptState       = api.PromptState
	ScheduleDetail    = api.ScheduleDetail
	ScheduleList      = api.ScheduleList
	CronList          = api.CronList
	RunRequest        = api.RunRequest
	RunStarted        = api.RunStarted
	Session           = api.Session
	BtwAnswer         = api.BtwAnswer
	BtwTurn           = api.BtwTurn
	Handoff           = api.Handoff
	ImportedSession   = api.ImportedSession
	SessionLinks      = api.SessionLinks
	SessionChanges    = api.SessionChanges
	ChangePR          = api.ChangePR
	FileEntry         = api.FileEntry
	FileList          = api.FileList
	FileWindow        = api.FileWindow
	FileMarks         = api.FileMarks
	FileDiff          = api.FileDiff
	FileFind          = api.FileFind
	FileHit           = api.FileHit
	FileSearch        = api.FileSearch
	PRCheck           = api.PRCheck
	PRComment         = api.PRComment
	PRThread          = api.PRThread
	PRInfo            = api.PRInfo
	PRCommit          = api.PRCommit
	PRFile            = api.PRFile
	PRView            = api.PRView
	PRFileDiff        = api.PRFileDiff
	PRDiffPage        = api.PRDiffPage
	PRSummary         = api.PRSummary
	PRList            = api.PRList
	CommitRow         = api.CommitRow
	CommitLog         = api.CommitLog
	CommitRefs        = api.CommitRefs
	CommitDetail      = api.CommitDetail
	SessionList       = api.SessionList
	SettingRow        = api.SettingRow
	Settings          = api.Settings
	Setup             = api.Setup
	State             = api.State
	TaskBoard         = api.TaskBoard
	TaskCard          = api.TaskCard
	TaskList          = api.TaskList
	TendList          = api.TendList
	TendPR            = api.TendPR
	TendRef           = api.TendRef
	WorkflowDetail    = api.WorkflowDetail
	WorkflowList      = api.WorkflowList
	Client            = api.Client
	ClientMsg         = api.ClientMsg
	BusClient         = api.BusClient
)
