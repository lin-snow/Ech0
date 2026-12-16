package setting

import "slices"

// SupportedLocales is the set of UI locales the instance ships with. Request
// validation uses it for setup; stored settings remain free-form so existing
// values are never rejected by a stricter read path.
var SupportedLocales = [...]string{"zh-CN", "en-US", "de-DE", "ja-JP"}

// IsSupportedLocale reports whether locale is one of the shipped locales.
func IsSupportedLocale(locale string) bool {
	return slices.Contains(SupportedLocales[:], locale)
}
