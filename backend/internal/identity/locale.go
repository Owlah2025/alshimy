package identity

// Locale is the language an Account's emails are written in. The site is
// Arabic only (BR-G1), so Arabic is the only valid value.
type Locale string

const LocaleArabic Locale = "ar"

func (l Locale) Valid() bool { return l == LocaleArabic }
