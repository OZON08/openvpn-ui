package controllers

import (
	"path/filepath"

	passlib "gopkg.in/hlandau/passlib.v1"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/validation"
	"github.com/beego/beego/v2/server/web"
)

type NewUser struct {
	NewLogin   string `orm:"size(64);unique" form:"NewLogin" valid:"Required;"`
	NewName    string `orm:"size(64);unique" form:"NewName" valid:"Required;"`
	NewIsAdmin bool   `orm:"default(false)" form:"IsAdmin" valid:"Required;"`
	NewEmail   string `orm:"size(64)" form:"NewEmail" valid:"Required;Email"`
	newPassword
}

// newPassword is one that an administrator sets for an account.
type newPassword struct {
	NewPassword   string
	NewRepassword string
	openID        bool // the account needs none
}

func (p *newPassword) Valid(v *validation.Validation) {
	if !p.openID {
		checkPassword(v, "NewPassword", p.NewPassword, "NewRepassword", p.NewRepassword)
	}
}

func checkPassword(v *validation.Validation, field, password, repeatedField, repeated string) {
	v.MinSize(password, 12, field+".MinSize")
	if password != repeated {
		_ = v.SetError(repeatedField, "Passwords do not match")
	}
}

// ownProfile is what users change about themselves. Empty password fields keep the password.
type ownProfile struct {
	Name       string `valid:"Required"`
	Email      string `valid:"Required;Email"`
	Password   string
	Repassword string
}

func (p *ownProfile) Valid(v *validation.Validation) {
	if p.Password != "" || p.Repassword != "" {
		checkPassword(v, "Password", p.Password, "Repassword", p.Repassword)
	}
}

type UserCertRow struct {
	User  *models.User
	Certs []string
}

type ProfileController struct {
	BaseController
}

func (c *ProfileController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		c.StopRun()
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{
		Title: "Profile",
	}
	if lib.OpenIDEnabled() {
		c.Data["openIDName"] = lib.OpenIDName()
	}
	uses, err := models.UsesOpenID(c.Userinfo.Id)
	if err != nil {
		logs.Error(err)
	}
	c.Data["ownOpenID"] = uses || err != nil
}

func (c *ProfileController) Get() {
	c.Data["profile"] = c.Userinfo
	c.TplName = "profile.html"

	if c.Userinfo.IsAdmin {
		o := orm.NewOrm()
		var users []*models.User
		if _, err := o.QueryTable("user").All(&users); err != nil {
			logs.Error("Failed to retrieve user profiles:", err)
			return
		}
		c.Data["users"] = users
		c.populateAdminCertData(users)
	}
}

func (c *ProfileController) Post() {
	c.TplName = "profile.html"
	c.Data["profile"] = c.Userinfo

	flash := web.NewFlash()

	user := models.User{}
	if err := c.ParseForm(&user); err != nil {
		logs.Error(err)
		flash.Error("%s", err.Error())
		flash.Store(&c.Controller)
		return
	}
	user.Login = c.Userinfo.Login
	c.Data["profile"] = user

	if c.Data["ownOpenID"] == true { // the first login with OpenID finds the account by the address
		user.Email = c.Userinfo.Email
		c.Data["profile"] = user
	}
	if c.Userinfo.Password == "" { // an account without a password does not get one here
		user.Password, user.Repassword = "", ""
	}
	if vMap := validate(&ownProfile{user.Name, user.Email, user.Password, user.Repassword}); vMap != nil {
		c.Data["validation"] = vMap
		c.List()
		return
	}

	columns := []string{"Name", "Email", "Updated"}
	if user.Password != "" {
		hash, err := passlib.Hash(user.Password)
		if err != nil {
			flash.Error("%s", c.T("Unable to hash password"))
			flash.Store(&c.Controller)
			return
		}
		c.Userinfo.Password = hash
		columns = append(columns, "Password")
	}
	c.Userinfo.Email = user.Email
	c.Userinfo.Name = user.Name
	if err := c.Userinfo.Update(columns...); err != nil {
		flash.Error("%s", err.Error())
	} else {
		flash.Success("%s", c.T("Profile has been updated!"))
		c.audit("user.update", c.Userinfo.Login)
	}
	flash.Store(&c.Controller)
	c.List()
}

func validate(form any) map[string]map[string]string {
	valid := validation.Validation{}
	b, err := valid.Valid(form)
	if err != nil {
		logs.Error(err)
		return nil
	}
	if !b {
		return lib.CreateValidationMap(valid)
	}
	return nil
}

// @router /profile/create [Create]
func (c *ProfileController) Create() {
	c.RequireAdmin()
	c.TplName = "profile.html"
	c.Data["profile"] = c.Userinfo
	flash := web.NewFlash()
	user := models.User{
		Login:   c.GetString("NewLogin"),
		Name:    c.GetString("NewName"),
		Email:   c.GetString("NewEmail"),
		IsAdmin: c.GetString("NewIsAdmin") == "on",
	}
	password := c.newPassword()

	uParams := NewUser{
		NewLogin:    c.GetString("NewLogin"),
		NewName:     c.GetString("NewName"),
		NewEmail:    c.GetString("NewEmail"),
		NewIsAdmin:  c.GetString("NewIsAdmin") == "on",
		newPassword: password,
	}

	if err := c.ParseForm(&user); err != nil {
		logs.Error(err)
		return
	}

	if vMap := validate(&uParams); vMap != nil {
		c.Data["validation"] = vMap
		c.List()
		return
	}

	o := orm.NewOrm()
	var existingUser models.User
	err := o.QueryTable("user").Filter("Login", user.Login).One(&existingUser)
	if err == nil {
		flash.Warning(c.T("User with login \"%s\" is already exists!"), user.Login)
		flash.Store(&c.Controller)
		logs.Info("User already exists:", user.Login)
		c.List()
		return
	} else if err != orm.ErrNoRows {
		logs.Error(err)
		return
	}

	var existingEmailUser models.User
	if emailErr := o.QueryTable("user").Filter("Email", user.Email).One(&existingEmailUser); emailErr == nil {
		flash.Warning(c.T("A user with email \"%s\" already exists!"), user.Email)
		flash.Store(&c.Controller)
		c.List()
		return
	}

	// The database assigns the ID and never reuses one. Sessions and assignments refer to it.
	newUser := models.User{
		Login:   user.Login,
		IsAdmin: user.IsAdmin,
		Name:    user.Name,
		Email:   user.Email,
	}
	if !password.openID {
		if newUser.Password, err = passlib.Hash(password.NewPassword); err != nil {
			logs.Error("Unable to hash password", err)
			return
		}
	}
	created, _, err := o.ReadOrCreate(&newUser, "Name")
	if err == nil && created && password.openID {
		if err = models.SwitchToOpenID(&newUser); err != nil {
			_ = models.DeleteUser(&newUser)
		}
	}
	if err == nil {
		if created {
			logs.Info("New user with login \"" + user.Login + "\" created successfully.")
			flash.Success(c.T("New user with login \"%s\" created successfully."), user.Login)
			c.audit("user.create", user.Login)
		} else {
			flash.Warning(c.T("A user with the name \"%s\" already exists!"), user.Name)
		}
	} else {
		logs.Error(err)
		flash.Error("%s", err.Error())
	}

	flash.Store(&c.Controller)
	c.List()
}

// newPassword reads the fields of views/common/login-method.html.
func (c *ProfileController) newPassword() newPassword {
	openID := c.GetString("method") == "openid" && lib.OpenIDEnabled()
	c.Data["openIDChosen"] = openID
	return newPassword{c.GetString("NewPassword"), c.GetString("NewRepassword"), openID}
}

// LoginMethod lets an administrator choose between password and OpenID for an account.
func (c *ProfileController) LoginMethod() {
	c.RequireAdmin()
	flash, target := web.NewFlash(), c.URLFor("ProfileController.Get")
	id, _ := c.GetInt64(":key")
	user := &models.User{Id: id}
	states, err := openIDStates()
	if err == nil {
		err = user.Read()
	}
	// Without a provider, this page is only the way back to a password
	if err != nil || id == 1 || !lib.OpenIDEnabled() && states[id] == "" {
		logs.Warn("The login of user %d cannot be changed: %v", id, err)
		flash.Error("%s", c.T("The login of this account cannot be changed."))
		c.redirectWithFlash(flash, target)
		return
	}
	c.TplName = "accountlogin.html"
	c.Data["breadcrumbs"] = &BreadCrumbs{Title: "Change login"}
	c.Data["account"], c.Data["openIDState"] = user, states[id]
	if !c.Ctx.Input.IsPost() {
		c.Data["openIDChosen"] = states[id] != ""
		return
	}

	password, detail := c.newPassword(), "password"
	if password.openID {
		detail, err = "OpenID", models.SwitchToOpenID(user)
	} else {
		if vMap := validate(&password); vMap != nil {
			c.Data["validation"] = vMap
			return
		}
		var hash string
		if hash, err = passlib.Hash(password.NewPassword); err == nil {
			err = models.SwitchToPassword(user, hash)
		}
	}
	if err != nil {
		logs.Error("The login of %s cannot be changed: %v", user.Login, err)
		flash.Error("%s", c.T("The login of this account cannot be changed."))
	} else {
		c.audit("user.login_method", user.Login, detail)
		flash.Success("%s", c.T("The login of the account was changed."))
	}
	c.redirectWithFlash(flash, target)
}

// openIDStates returns "connected" or "waiting" for each account that uses OpenID.
func openIDStates() (map[int64]string, error) {
	accounts, err := models.OpenIDAccounts()
	states := make(map[int64]string, len(accounts))
	for id, connected := range accounts {
		if states[id] = "waiting"; connected {
			states[id] = "connected"
		}
	}
	return states, err
}

// @router /profile [post]
func (c *ProfileController) List() {
	c.TplName = "profile.html"
	if !c.Userinfo.IsAdmin {
		return
	}
	o := orm.NewOrm()
	var users []*models.User
	if _, err := o.QueryTable("user").All(&users); err != nil {
		logs.Error("Failed to retrieve user profiles:", err)
		return
	}
	c.Data["users"] = users
	c.populateAdminCertData(users)
}

func (c *ProfileController) populateAdminCertData(users []*models.User) {
	var err error
	if c.Data["openIDStates"], err = openIDStates(); err != nil {
		logs.Error(err)
	}
	if c.Data["secondFactors"], err = models.SecondFactorMethods(); err != nil {
		logs.Error(err)
	}
	if c.Data["secondFactorRequired"], err = models.SecondFactorRequired(); err != nil {
		logs.Error(err)
	}
	var assignments []UserCertRow
	for _, u := range users {
		certs, _ := models.CertsForUser(u.Id)
		assignments = append(assignments, UserCertRow{User: u, Certs: certs})
	}
	c.Data["userCertAssignments"] = assignments

	pkiIndex := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt")
	allCerts, err := lib.ReadCerts(pkiIndex)
	if err != nil {
		logs.Error("Profile: ReadCerts error:", err)
	}
	assigned, _ := models.AllAssignedCerts()
	assignedSet := make(map[string]struct{}, len(assigned))
	for _, n := range assigned {
		assignedSet[n] = struct{}{}
	}

	var certNames []string
	var assignedCertNames []string
	for _, cert := range allCerts {
		if cert.Details == nil || cert.Details.Name == "server" || cert.EntryType != "V" {
			continue
		}
		if _, taken := assignedSet[cert.Details.Name]; taken {
			assignedCertNames = append(assignedCertNames, cert.Details.Name)
		} else {
			certNames = append(certNames, cert.Details.Name)
		}
	}
	c.Data["allCertNames"] = certNames
	c.Data["assignedCertNames"] = assignedCertNames
}

// @router /profile/delete/:key [post]
func (c *ProfileController) DeleteUser() {
	c.RequireAdmin()
	flash := web.NewFlash()
	target := c.URLFor("ProfileController.Get")
	id, err := c.GetInt(":key")
	if err != nil || id == 1 {
		flash.Error("%s", c.T("This user cannot be deleted"))
		c.redirectWithFlash(flash, target)
		return
	}

	o := orm.NewOrm()
	user := models.User{Id: int64(id)}
	if err := o.Read(&user); err != nil {
		logs.Error("Failed to get user:", err)
		flash.Error("%s", c.T("User not found"))
		c.redirectWithFlash(flash, target)
		return
	}

	if err := models.DeleteUser(&user); err != nil {
		logs.Error("Failed to delete user \""+user.Login+"\" profile:", err)
		flash.Error(c.T("Failed to delete user \"%s\" profile"), user.Login)
		c.redirectWithFlash(flash, target)
		return
	}

	logs.Info("User with login \""+user.Login+"\" deleted. It had user ID: ", id)
	flash.Success(c.T("User \"%s\" deleted successfully."), user.Login)
	c.audit("user.delete", user.Login)
	c.redirectWithFlash(flash, target)
}

// RequireSecondFactor switches the requirement for all users on or off.
func (c *ProfileController) RequireSecondFactor() {
	c.RequireAdmin()
	flash, required := web.NewFlash(), c.GetString("required") == "on"
	own, err := models.GetSecondFactor(c.Userinfo.Id)
	if err == nil && required && own == nil {
		flash.Error("%s", c.T("Set up two-factor authentication for your own account first."))
		c.redirectWithFlash(flash, c.URLFor("TwoFactorController.Get"))
		return
	}
	if err == nil {
		err = models.RequireSecondFactor(required)
	}
	if err != nil {
		logs.Error(err)
		flash.Error("%s", c.T("The change could not be saved."))
	} else if required {
		c.audit("2fa.require", "on")
		flash.Success("%s", c.T("All users now need two-factor authentication."))
	} else {
		c.audit("2fa.require", "off")
		flash.Success("%s", c.T("Two-factor authentication is optional now."))
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

// ResetSecondFactor helps a user who lost it. The own one needs a code, so a stolen session cannot remove it.
func (c *ProfileController) ResetSecondFactor() {
	c.RequireAdmin()
	flash := web.NewFlash()
	id, err := c.GetInt64(":key")
	user := models.User{Id: id}
	if err == nil {
		err = user.Read("Id")
	}
	if err != nil {
		flash.Error("%s", c.T("User not found"))
	} else if id == c.Userinfo.Id {
		flash.Error("%s", c.T("Change your own two-factor authentication on its page."))
	} else if removed, err := models.RemoveSecondFactor(id); err != nil {
		logs.Error(err)
		flash.Error("%s", c.T("The change could not be saved."))
	} else if removed {
		c.audit("2fa.reset", user.Login)
		flash.Success(c.T("Two-factor authentication of \"%s\" was reset."), user.Login)
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

func (c *ProfileController) AssignCert() {
	if !c.Userinfo.IsAdmin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		return
	}
	flash := web.NewFlash()
	userID, err := c.GetInt64("userID")
	if err != nil {
		flash.Error("%s", c.T("Invalid user ID"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	certName := c.GetString("certName")
	if !lib.SafeNameRegex.MatchString(certName) {
		flash.Error("%s", c.T("Invalid certificate name"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	if err := models.AssignCert(userID, certName); err != nil {
		logs.Error("AssignCert failed:", err)
		flash.Error(c.T("Failed to assign certificate: %s"), err.Error())
	} else {
		flash.Success(c.T("Certificate \"%s\" assigned successfully"), certName)
		c.audit("cert.assign", certName)
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

func (c *ProfileController) RemoveCert() {
	if !c.Userinfo.IsAdmin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		return
	}
	flash := web.NewFlash()
	userID, err := c.GetInt64("userID")
	if err != nil {
		flash.Error("%s", c.T("Invalid user ID"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	certName := c.GetString("certName")
	if !lib.SafeNameRegex.MatchString(certName) {
		flash.Error("%s", c.T("Invalid certificate name"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	if err := models.RemoveCert(userID, certName); err != nil {
		logs.Error("RemoveCert failed:", err)
		flash.Error(c.T("Failed to remove certificate: %s"), err.Error())
	} else {
		flash.Success(c.T("Certificate \"%s\" removed"), certName)
		c.audit("cert.unassign", certName)
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

func (c *ProfileController) TransferCert() {
	if !c.Userinfo.IsAdmin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		return
	}
	flash := web.NewFlash()
	fromUserID, err := c.GetInt64("fromUserID")
	if err != nil {
		flash.Error("%s", c.T("Invalid source user ID"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	toUserID, err := c.GetInt64("toUserID")
	if err != nil {
		flash.Error("%s", c.T("Invalid target user ID"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	certName := c.GetString("certName")
	if !lib.SafeNameRegex.MatchString(certName) {
		flash.Error("%s", c.T("Invalid certificate name"))
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	if err := models.TransferCert(fromUserID, toUserID, certName); err != nil {
		logs.Error("TransferCert failed:", err)
		flash.Error(c.T("Transfer failed: %s"), err.Error())
	} else {
		flash.Success(c.T("Certificate \"%s\" transferred successfully"), certName)
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

func (c *ProfileController) SeedCerts() {
	if !c.Userinfo.IsAdmin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		return
	}
	flash := web.NewFlash()
	pkiIndex := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt")
	allCerts, err := lib.ReadCerts(pkiIndex)
	if err != nil {
		flash.Error(c.T("Could not read PKI: %s"), err.Error())
		c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
		return
	}
	var certNames []string
	for _, cert := range allCerts {
		if cert.Details != nil && cert.EntryType == "V" {
			certNames = append(certNames, cert.Details.Name)
		}
	}
	n, err := models.SeedAssignmentsFromLogin(certNames)
	if err != nil {
		logs.Error("SeedCerts failed:", err)
		flash.Error(c.T("Seed failed: %s"), err.Error())
	} else {
		flash.Success(c.T("Seeded %d assignment(s) from login names"), n)
	}
	c.redirectWithFlash(flash, c.URLFor("ProfileController.Get"))
}

// @router /profile/edit/:key [post]
func (c *ProfileController) EditUser() {
	c.RequireAdmin()
	c.TplName = "profile.html"
	flash := web.NewFlash()
	id, err := c.GetInt(":key")
	if err != nil {
		logs.Error("Failed to get user ID:", err)
		return
	}

	o := orm.NewOrm()
	user := models.User{Id: int64(id)}
	if err := o.Read(&user); err != nil {
		logs.Error("Failed to read user \""+user.Name+"\" profile:", err)
		flash.Error(c.T("Failed to read user \"%s\" profile"), user.Name)
		flash.Store(&c.Controller)
		c.List()
		return
	}

	// Updating form "username" and "email" fields
	username := c.GetString("name")
	email := c.GetString("email")

	if username != "" {
		user.Name = username
	}
	if email != "" {
		user.Email = email
	}

	if err := user.Update("Name", "Email", "Updated"); err != nil {
		logs.Error("Failed to update user \""+user.Name+"\" profile:", err)
		flash.Error(c.T("Failed to update user \"%s\" profile"), user.Name)
		flash.Store(&c.Controller)
		c.List()
		return
	}

	logs.Info("Updated user profile with ID", id)
	flash.Success(c.T("User \"%s\" updated successfully"), user.Name)
	flash.Store(&c.Controller)
	c.List()
}
