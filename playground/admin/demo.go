package admin

import (
	"sync"

	alfakit "github.com/alfasixbh/alfakit-go"

	"app/demo"
)

var demoOnce sync.Once

// UseDemoMode turns the panels into the public demo's (ALFAKIT_DEMO=true): no registration,
// password reset, email verification or profile page (everyone shares one account, whose
// email and password must stay as the sign-in page shows them), the demo account on every
// sign-in page and the next reset in the sidebar. The routes call it before they register
// the panels.
func UseDemoMode() {
	demoOnce.Do(func() {
		Panel.Registration(nil).PasswordResetUsing(nil).EmailVerificationUsing(nil).Profile(nil)
		for _, panel := range []*alfakit.Panel{Panel, Team, ReportsPanel} {
			panel.SlotUsing("auth.login.form.before", demo.LoginNotice).
				SlotUsing("sidebar.footer", demo.ResetNote)
		}
	})
}
