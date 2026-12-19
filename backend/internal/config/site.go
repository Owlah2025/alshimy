package config

// Site configuration (data-model.md, "Site configuration"). Spec 002 moves
// these values into an admin-editable site_settings table (BR-G7); until then
// they come from the environment with these defaults.
const (
	DefaultSiteName            = "موقع الشيخ أحمد بن علي الشيمي"
	DefaultSiteSheikhName      = "الشيخ أحمد بن علي الشيمي"
	DefaultSiteSheikhShortName = "الشيخ الشيمي"
	DefaultSiteMosqueLine      = "دروس ومحاضرات مسجد الدفراوي"
)

// SiteSettings holds the names and links the site shows. An empty link is
// hidden by the frontend.
type SiteSettings struct {
	name           string
	sheikhName     string
	sheikhShort    string
	mosqueLine     string
	youtubeURL     string
	facebookURL    string
	telegramURL    string
	telegramBotURL string
}

func (s SiteSettings) Name() string            { return s.name }
func (s SiteSettings) SheikhName() string      { return s.sheikhName }
func (s SiteSettings) SheikhShortName() string { return s.sheikhShort }
func (s SiteSettings) MosqueLine() string      { return s.mosqueLine }
func (s SiteSettings) YouTubeURL() string      { return s.youtubeURL }
func (s SiteSettings) FacebookURL() string     { return s.facebookURL }
func (s SiteSettings) TelegramURL() string     { return s.telegramURL }
func (s SiteSettings) TelegramBotURL() string  { return s.telegramBotURL }
