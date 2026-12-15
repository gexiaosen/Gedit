//go:build dev

package i18n

// buildStrict mirrors GEDIT_I18N_STRICT=1: a dev build (-tags dev) reports
// missing keys; production builds stay silent and fall back to zh-Hans.
const buildStrict = true
