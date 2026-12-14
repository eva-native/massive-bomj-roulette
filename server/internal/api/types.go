// Package api holds request and response types of the HTTP API.
// tygo generates web/src/api/types.gen.ts from this package.
package api

import "encoding/json"

// ErrorResponse is the body of every non-2xx JSON response.
type ErrorResponse struct {
	Error string `json:"error"`
}

// AppConfig tells the frontend which login methods are available.
type AppConfig struct {
	DiscordLogin bool `json:"discordLogin"`
	DevLogin     bool `json:"devLogin"`
}

// Me is the logged-in user.
type Me struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
	IsAdmin   bool   `json:"isAdmin"`
}

type DevLoginRequest struct {
	Name string `json:"name"`
}

type Preferences struct {
	Theme      string `json:"theme"`
	Compact    bool   `json:"compact"`
	JudgeBadge bool   `json:"judgeBadge"`
	TimerHint  bool   `json:"timerHint"`
}

type PreferencesPatch struct {
	Theme      *string `json:"theme,omitempty"`
	Compact    *bool   `json:"compact,omitempty"`
	JudgeBadge *bool   `json:"judgeBadge,omitempty"`
	TimerHint  *bool   `json:"timerHint,omitempty"`
}

// --- events -------------------------------------------------------------------

// EventSummary is one row of the events list.
type EventSummary struct {
	Slug          string `json:"slug"`
	Title         string `json:"title"`
	Status        string `json:"status"` // "active" | "finished"
	Participants  int    `json:"participants"`
	IsParticipant bool   `json:"isParticipant"`
	IsJudge       bool   `json:"isJudge"`
}

type CreateEventRequest struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

// EventSettings are the rule parameters of an event.
type EventSettings struct {
	// Legacy settings fields kept for older API clients. These rules are fixed.
	JournalTimeZone string     `json:"journalTimeZone,omitempty"`
	StartSpins      int        `json:"startSpins"`
	SpinsByHours    []SpinsRow `json:"spinsByHours"`
	// Item weight overrides by item id.
	Weights map[string]int `json:"weights"`
	// Items switched off for this event.
	Disabled []string `json:"disabled"`
	// Item parameter overrides: item id → parameter name → value.
	Params map[string]map[string]int `json:"params"`
	// Discord webhook for notifications; visible to judges only.
	WebhookURL string `json:"webhookUrl,omitempty"`
	// How long the wheel turns, in seconds; 0 keeps the default. The game
	// setting also covers the movie wheel, the item one the drop wheel.
	GameWheelSeconds int `json:"gameWheelSeconds"`
	ItemWheelSeconds int `json:"itemWheelSeconds"`
	// Points for the fastest completion of a game; not set means 5.
	RecordPoints *int `json:"recordPoints,omitempty"`
	// How many games one member may add to the pool; 0 means no limit.
	// Judges are not limited.
	MaxGamesPerMember int `json:"maxGamesPerMember"`
	// JudgeGameSubmissions lets judges enter games on behalf of participants.
	JudgeGameSubmissions bool `json:"judgeGameSubmissions,omitempty"`
	// GameSubmissionDeadline is the final calendar day (MSK) for participant submissions.
	GameSubmissionDeadline string `json:"gameSubmissionDeadline,omitempty"`
	// InviteOnly lets people join only with the invite link. InviteCode is
	// made by the server and visible to judges only.
	InviteOnly bool   `json:"inviteOnly"`
	InviteCode string `json:"inviteCode,omitempty"`
	// Icons are pictures for items, by item id (https links). Items without
	// one show their default emoji.
	Icons map[string]string `json:"icons"`
}

const DefaultJournalTimeZone = "Europe/Moscow"

type SpinsRow struct {
	MinHours int `json:"minHours"`
	Spins    int `json:"spins"`
}

type Member struct {
	UserID        int64   `json:"userId"`
	Name          string  `json:"name"`
	AvatarURL     string  `json:"avatarUrl"`
	IsParticipant bool    `json:"isParticipant"`
	IsJudge       bool    `json:"isJudge"`
	DisplayName   *string `json:"displayName" tstype:"string | null,required"`
}

// Membership is the current user's roles in an event.
type Membership struct {
	IsParticipant bool `json:"isParticipant"`
	IsJudge       bool `json:"isJudge"`
}

type EventDetail struct {
	Slug     string        `json:"slug"`
	Title    string        `json:"title"`
	Status   string        `json:"status"`
	Settings EventSettings `json:"settings"`
	Members  []Member      `json:"members"`
	// Me is null when the current user is not a member (or not logged in).
	Me *Membership `json:"me" tstype:"Membership | null,required"`
}

// UpdateEventRequest changes only the fields that are set.
type UpdateEventRequest struct {
	Title    *string        `json:"title,omitempty"`
	Settings *EventSettings `json:"settings,omitempty"`
}

// UpdateMemberRequest changes only the roles that are set. A member without
// any role stays in the list but neither plays nor judges.
type UpdateMemberRequest struct {
	IsParticipant *bool `json:"isParticipant,omitempty"`
	IsJudge       *bool `json:"isJudge,omitempty"`
}

type UpdateMemberProfileRequest struct {
	DisplayName json.RawMessage `json:"displayName" tstype:"string | null,required"`
}

// ItemDef is an item of the catalog with the event's settings.
type ItemDef struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Concept       string        `json:"concept"`
	Kind          string        `json:"kind"` // "effect" | "bonus" | "drop"
	DefaultWeight int           `json:"defaultWeight"`
	Weight        int           `json:"weight"`
	Enabled       bool          `json:"enabled"`
	Grantable     bool          `json:"grantable"`
	SpecialGames  []SpecialGame `json:"specialGames"`
	Params        []ItemParam   `json:"params"`
}

// ItemParam is a number of an item's rule; Value is the event's setting.
type ItemParam struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Default int    `json:"default"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Value   int    `json:"value"`
}

type SpecialGame struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// --- games and movies -----------------------------------------------------------

type GameInput struct {
	SubmittedBy int64  `json:"submittedBy,omitempty"`
	Title       string `json:"title"`
	HLTBHours   int    `json:"hltbHours"`
	Rating      int    `json:"rating"`
	Year        int    `json:"year"`
	// CoverURL is an optional https link to a cover picture.
	CoverURL string `json:"coverUrl"`
	// SpecialKey identifies a private pool. Empty for regular games.
	SpecialKey  string          `json:"specialKey"`
	Description json.RawMessage `json:"description,omitempty" tstype:"string | null"`
}

type Game struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	HLTBHours   int     `json:"hltbHours"`
	Rating      int     `json:"rating"`
	Year        int     `json:"year"`
	SpecialKey  string  `json:"specialKey"`
	BasePoints  int     `json:"basePoints"`
	AddedBy     int64   `json:"addedBy"`
	AddedByName string  `json:"addedByName"`
	CoverURL    string  `json:"coverUrl"`
	Description *string `json:"description" tstype:"string | null,required"`
}

type MovieInput struct {
	Title     string          `json:"title"`
	Year      json.RawMessage `json:"year,omitempty" tstype:"number | null"`
	Rating    json.RawMessage `json:"rating,omitempty" tstype:"number | null"`
	PosterURL *string         `json:"posterUrl,omitempty" tstype:"string"`
}

type Movie struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	AddedBy     int64    `json:"addedBy"`
	AddedByName string   `json:"addedByName"`
	Year        *int32   `json:"year" tstype:"number | null,required"`
	Rating      *float64 `json:"rating" tstype:"number | null,required"`
	PosterURL   string   `json:"posterUrl,omitempty"`
}

// --- play ---------------------------------------------------------------------

// PlayerView is everything about one player's game in an event: the current
// turn, items, pocket, history and points. The UI draws the turn from it
// without knowing the rules.
type PlayerView struct {
	Player PlayerRef `json:"player"`
	// CanAct is true when the viewer is this player and may take the
	// current step.
	CanAct bool      `json:"canAct"`
	Turn   *TurnView `json:"turn" tstype:"TurnView | null,required"`
	// Pocket holds bonuses kept for later.
	Pocket  []ItemView        `json:"pocket"`
	History []PlaythroughView `json:"history"`
	Points  int               `json:"points"`
	Entries []PointEntry      `json:"entries"`
}

type PlayerRef struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`
}

type TurnView struct {
	ID     int64      `json:"id"`
	Number int        `json:"number"`
	Reason string     `json:"reason"` // "start" | "completed" | "dropped" | "tech"
	Steps  []StepView `json:"steps"`
	// Current is the step to take now; null while waiting for the judge.
	Current *StepView `json:"current" tstype:"StepView | null,required"`
	// Wheel is set when the current step is a spin.
	Wheel       *WheelView       `json:"wheel" tstype:"WheelView | null,required"`
	Playthrough *PlaythroughView `json:"playthrough" tstype:"PlaythroughView | null,required"`
	// Items work on this turn's game: rolled effects, the drop debuff,
	// bonuses used on it and multi-game items still running.
	Items []ItemView `json:"items"`
	// Waiting explains why nothing can be done right now, if so.
	Waiting         string       `json:"waiting"`
	PrivateGamePool bool         `json:"privateGamePool,omitempty"`
	Receipt         *ItemReceipt `json:"receipt,omitempty"`
}

type ItemReceipt struct {
	SpinID  int64  `json:"spinId"`
	Item    Sector `json:"item"`
	Concept string `json:"concept"`
}

type StepView struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Done bool   `json:"done"`
	// Result is a short label of what happened ("Зарплата", a game title…).
	Result string `json:"result"`
	// AddedBy names the item that added the step, if any.
	AddedBy string `json:"addedBy"`
	// Options for game, player or item choices.
	Options []Option `json:"options"`
	Movie   *Movie   `json:"movie,omitempty"`
}

type Option struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

type WheelView struct {
	Kind    string   `json:"kind"` // items | drops | games | movies
	Sectors []Sector `json:"sectors"`
}

type Sector struct {
	Label  string `json:"label"`
	Weight int    `json:"weight"`
	// Kind of the item for item wheels ("effect" | "bonus" | "drop"), empty otherwise.
	Kind string `json:"kind"`
	// DefID is the item's id on item wheels, for its icon; empty otherwise.
	DefID string `json:"defId"`
}

type PlaythroughView struct {
	ID           int64          `json:"id"`
	GameID       int64          `json:"gameId"`
	Game         string         `json:"game"`
	HLTBHours    int            `json:"hltbHours"`
	BasePoints   int            `json:"basePoints"`
	CoverURL     string         `json:"coverUrl"`
	Outcome      string         `json:"outcome"` // "" | "completed" | "dropped" | "tech"
	Hours        float64        `json:"hours"`
	Review       string         `json:"review"`
	Rating       *int           `json:"rating" tstype:"number | null,required"`
	Effects      []ReportEffect `json:"effects" tstype:"ReportEffect[] | null,required"`
	Confirmed    bool           `json:"confirmed"`
	Rejected     bool           `json:"rejected,omitempty"`
	RejectReason string         `json:"rejectReason,omitempty"`
	Points       int            `json:"points"`
	// CatalogRating is the selected game's catalogue rating on a 0–100 scale.
	CatalogRating *int `json:"catalogRating,omitempty" tstype:"number"`
	// TimerMs is the time the player saved with the timer; set in the
	// judge's queue to compare with the hours.
	TimerMs int64 `json:"timerMs"`
	// Preview is set for the player while they play this game, for the
	// outcome form.
	Preview      *OutcomePreview `json:"preview,omitempty"`
	MovieReviews []MovieReview   `json:"movieReviews,omitempty"`
}

type MovieReview struct {
	StepID       int64  `json:"stepId"`
	Movie        Movie  `json:"movie"`
	Rating       int    `json:"rating"`
	Review       string `json:"review"`
	Rejected     bool   `json:"rejected,omitempty"`
	RejectReason string `json:"rejectReason,omitempty"`
}

type ReportEffect struct {
	ItemID  int64  `json:"itemId"`
	DefID   string `json:"defId"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Blocked bool   `json:"blocked"`
	Concept string `json:"concept,omitempty"`
}

// OutcomePreview is how the player's total would change with each outcome
// of the game in progress, scored by the engine on a copy of the event.
type OutcomePreview struct {
	Dropped int `json:"dropped"`
	// CompletedAtHLTB is a completion in exactly the HLTB hours; each hour
	// faster adds a point of speed.
	CompletedAtHLTB int `json:"completedAtHltb"`
}

type ItemView struct {
	ID        int64  `json:"id"`
	DefID     string `json:"defId"`
	Name      string `json:"name"`
	Concept   string `json:"concept"`
	Kind      string `json:"kind"`
	Placement string `json:"placement"` // pending | pocket | attached | used
	Blocked   bool   `json:"blocked"`
	// Status describes multi-game items: "2 из 3".
	Status string `json:"status"`
	// Note is the item's own remark: "Часть 2", the rolled movie, the chosen friend.
	Note         string      `json:"note"`
	Fields       []FieldView `json:"fields"`
	NeedsConfirm bool        `json:"needsConfirm"`
	Confirmed    bool        `json:"confirmed"`
	Rejected     bool        `json:"rejected"`
	RejectReason string      `json:"rejectReason,omitempty"`
	// Locked: the owner sent the fields to the judge and cannot change them
	// until the judge rejects. Judges can always edit.
	Locked bool `json:"locked"`
	// UseLabel is set for items that can be used by hand; CanUse says
	// whether it is possible right now, UseHint why not.
	UseLabel    string       `json:"useLabel"`
	CanUse      bool         `json:"canUse"`
	UseHint     string       `json:"useHint"`
	MovieReview *MovieReview `json:"movieReview,omitempty"`
}

type FieldView struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"` // bool | int | text | url | player | players
	By       string `json:"by"`   // player | judge
	Optional bool   `json:"optional"`
	Value    any    `json:"value"`
}

type PointEntry struct {
	Game   string `json:"game"`
	Label  string `json:"label"`
	Points int    `json:"points"`
	// From names the player whose game gave these points, if not one's own.
	From string `json:"from"`
}

// SpinResult tells the UI where the wheel stops.
type SpinResult struct {
	Wheel  WheelView  `json:"wheel"`
	Result int        `json:"result"` // index into wheel.sectors
	Label  string     `json:"label"`
	View   PlayerView `json:"view"`
}

type ChooseRequest struct {
	Choice int64 `json:"choice"`
}

type WatchMovieRequest struct {
	Rating int    `json:"rating"`
	Review string `json:"review"`
}

type FinishRequest struct {
	Outcome string  `json:"outcome"` // "completed" | "dropped" | "tech"
	Hours   float64 `json:"hours"`
	Review  string  `json:"review"`
	Rating  *int    `json:"rating,omitempty"`
}

// PlayTime is the time a player saved for the game they are playing now:
// the sum of the timer sessions plus anything typed in. Playthrough is 0
// when the player is not playing. CanEdit says whether the viewer may add
// to it or change it.
type PlayTime struct {
	Playthrough int64 `json:"playthrough"`
	TotalMs     int64 `json:"totalMs"`
	CanEdit     bool  `json:"canEdit"`
}

// PlayTimeRequest either adds a session to the total (AddMs) or replaces
// the total (SetMs, when not null).
type PlayTimeRequest struct {
	AddMs int64  `json:"addMs"`
	SetMs *int64 `json:"setMs" tstype:"number | null"`
}

type InputRequest struct {
	Values map[string]any `json:"values"`
}

// MaxReview caps the length of a game review, in characters (Unicode code
// points) after trimming spaces at the ends. The frontend gets it via tygo.
const MaxReview = 10000

type EditPlaythroughRequest struct {
	Hours  float64 `json:"hours"`
	Review string  `json:"review"`
}

type EditReviewRequest struct {
	Review string `json:"review"`
}

type ConfirmRequest struct {
	Accept bool   `json:"accept"`
	Reason string `json:"reason,omitempty"`
}

const MaxPointsOverride = 1000

type ConfirmPlaythroughRequest struct {
	Accept         bool   `json:"accept"`
	Reason         string `json:"reason,omitempty"`
	PointsOverride *int   `json:"pointsOverride,omitempty"`
	Revision       *int64 `json:"revision,omitempty"`
}

type GrantItemRequest struct {
	RequestID    string `json:"requestId"`
	TargetUserID int64  `json:"targetUserId"`
	DefID        string `json:"defId"`
	Reason       string `json:"reason"`
}

const MaxPointGrant = 1000

type GrantPointsRequest struct {
	RequestID    string `json:"requestId"`
	TargetUserID int64  `json:"targetUserId"`
	Points       int    `json:"points"`
	Reason       string `json:"reason"`
}

type GrantItemResponse struct {
	Item       ItemView `json:"item"`
	ActivityID int64    `json:"activityId"`
}

// LeaderboardRow is one player's standing.
type LeaderboardRow struct {
	Player        PlayerRef `json:"player"`
	Points        int       `json:"points"`
	Completed     int       `json:"completed"`
	Dropped       int       `json:"dropped"`
	AverageRating *float64  `json:"averageRating" tstype:"number | null,required"`
	RatingCount   int       `json:"ratingCount"`
	// Playing is the title of the current game, if any.
	Playing string `json:"playing"`
}

// QueueEntry is something waiting for a judge.
type QueueEntry struct {
	Kind   string    `json:"kind"` // "playthrough" | "item"
	ID     int64     `json:"id"`
	Player PlayerRef `json:"player"`
	Title  string    `json:"title"`
	// For playthroughs.
	Playthrough *PlaythroughView `json:"playthrough" tstype:"PlaythroughView | null,required"`
	// For items.
	Item         *ItemView     `json:"item" tstype:"ItemView | null,required"`
	Game         string        `json:"game"`
	ScorePreview *ScorePreview `json:"scorePreview,omitempty"`
	Revision     *int64        `json:"revision,omitempty"`
}

type ScorePreview struct {
	PlaythroughPoints int `json:"playthroughPoints"`
	PlayerPointsDelta int `json:"playerPointsDelta"`
}

type ActivityEntry struct {
	ID           int64         `json:"id"`
	Kind         string        `json:"kind"`
	Message      string        `json:"message"`
	ActorName    string        `json:"actorName"`
	CreatedAt    string        `json:"createdAt"`
	ActorUserID  *int64        `json:"actorUserId" tstype:"number | null,required"`
	TargetUserID *int64        `json:"targetUserId" tstype:"number | null,required"`
	Outcome      *string       `json:"outcome" tstype:"string | null,required"`
	PointsDelta  *int64        `json:"pointsDelta" tstype:"number | null,required"`
	PointChanges []PointChange `json:"pointChanges,omitempty"`
	// Spin is set for spins, so viewers (the OBS overlay) can replay the wheel.
	Spin *SpinInfo `json:"spin" tstype:"SpinInfo | null,required"`
}

type PointChange struct {
	UserID int64 `json:"userId"`
	Delta  int   `json:"delta"`
}

type ActivityStats struct {
	Date     string `json:"date"`
	TimeZone string `json:"timeZone"`
	Count    int64  `json:"count"`
}

// SpinInfo is the snapshot of a spin in the journal.
type SpinInfo struct {
	Player string    `json:"player"`
	Wheel  WheelView `json:"wheel"`
	Result int       `json:"result"`
	Label  string    `json:"label"`
}
