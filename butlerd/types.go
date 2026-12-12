package butlerd

import (
	"fmt"
	"time"

	"github.com/itchio/butler/butlerd/jsonrpc2"
	"github.com/itchio/dash"

	"github.com/itchio/hush"
	"github.com/itchio/hush/manifest"

	validation "github.com/go-ozzo/ozzo-validation"
	itchio "github.com/itchio/go-itchio"
)

// When using TCP transport, must be the first message sent
//
// @name Meta.Authenticate
// @category Utilities
// @caller client
type MetaAuthenticateParams struct {
	Secret string `json:"secret"`
}

func (p MetaAuthenticateParams) Validate() error {
	return nil
}

type MetaAuthenticateResult struct {
	OK bool `json:"ok"`
}

// When called, defines the entire duration of the daemon's life.
//
// Cancelling that conversation (or closing the TCP connection) will
// shut down the daemon after all other requests have finished. This
// allows gracefully switching to another daemon.
//
// This conversation is also used to send all global notifications,
// regarding data that's fetched, network state, etc.
//
// Note that this call never returns - you have to cancel it when you're
// done with the daemon.
//
// @name Meta.Flow
// @category Utilities
// @caller client
type MetaFlowParams struct {
}

func (p MetaFlowParams) Validate() error {
	return nil
}

type MetaFlowResult struct {
}

// When called, gracefully shutdown the butler daemon.
// @name Meta.Shutdown
// @category Utilities
// @caller client
type MetaShutdownParams struct {
}

func (p MetaShutdownParams) Validate() error {
	return nil
}

type MetaShutdownResult struct {
}

// The first notification sent when @@MetaFlowParams is called.
//
// @category Utilities
type MetaFlowEstablishedNotification struct {
	// The identifier of the daemon process for which the flow was established
	PID int64 `json:"pid"`
}

//----------------------------------------------------------------------
// Version
//----------------------------------------------------------------------

// Retrieves the version of the butler instance the client
// is connected to.
//
// This endpoint is meant to gather information when reporting
// issues, rather than feature sniffing. Conforming clients should
// automatically download new versions of butler, see the **Updating** section.
//
// @name Version.Get
// @category Utilities
// @tags Offline
// @caller client
type VersionGetParams struct{}

type VersionGetResult struct {
	// Something short, like `v8.0.0`
	Version string `json:"version"`

	// Something long, like `v8.0.0, built on Aug 27 2017 @ 01:13:55, ref d833cc0aeea81c236c81dffb27bc18b2b8d8b290`
	VersionString string `json:"versionString"`
}

func (p VersionGetParams) Validate() error {
	return nil
}

// @name Network.SetSimulateOffline
// @category Utilities
// @caller client
type NetworkSetSimulateOfflineParams struct {
	// If true, all operations after this point will behave
	// as if there were no network connections
	Enabled bool `json:"enabled"`
}

func (p NetworkSetSimulateOfflineParams) Validate() error {
	return nil
}

type NetworkSetSimulateOfflineResult struct{}

// @name Network.SetBandwidthThrottle
// @category Utilities
// @caller client
type NetworkSetBandwidthThrottleParams struct {
	// If true, will limit. If false, will clear any bandwidth throttles in place
	Enabled bool `json:"enabled"`
	// The target bandwidth, in kbps
	Rate int64 `json:"rate"`
}

func (p NetworkSetBandwidthThrottleParams) Validate() error {
	return nil
}

type NetworkSetBandwidthThrottleResult struct{}

//----------------------------------------------------------------------
// Profile
//----------------------------------------------------------------------

// Lists remembered profiles
//
// @name Profile.List
// @category Profile
// @caller client
type ProfileListParams struct {
}

func (p ProfileListParams) Validate() error {
	return nil
}

type ProfileListResult struct {
	// A list of remembered profiles
	Profiles []*Profile `json:"profiles"`
}

// Represents a user for which we have profile information,
// ie. that we can connect as, etc.
type Profile struct {
	// itch.io user ID, doubling as profile ID
	ID int64 `json:"id"`

	// Timestamp the user last connected at (to the client)
	LastConnected time.Time `json:"lastConnected"`

	// User information
	User *itchio.User `json:"user"`
}

// Add a new profile by password login
//
// @deprecated Password login over API is deprecated and will be removed in a future version, as it is not compatible with all login types (e.g. social logins) or two-factor authentication. Use Profile.LoginWithOAuthCode instead.
//
// @name Profile.LoginWithPassword
// @category Profile
// @caller client
type ProfileLoginWithPasswordParams struct {
	// The username (or e-mail) to use for login
	Username string `json:"username"`

	// The password to use
	Password string `json:"password"`

	// Set to true if you want to force recaptcha
	// @optional
	ForceRecaptcha bool `json:"forceRecaptcha"`
}

func (p ProfileLoginWithPasswordParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Username, validation.Required),
		validation.Field(&p.Password, validation.Required),
	)
}

type ProfileLoginWithPasswordResult struct {
	// Information for the new profile, now remembered
	Profile *Profile `json:"profile"`

	// Profile cookie for website
	Cookie map[string]string `json:"cookie"`
}

// Add a new profile by API key login. This can be used
// for integration tests, for example. Note that no cookies
// are returned for this kind of login.
//
// @name Profile.LoginWithAPIKey
// @category Profile
// @caller client
type ProfileLoginWithAPIKeyParams struct {
	// The API token to use
	APIKey string `json:"apiKey"`
}

func (p ProfileLoginWithAPIKeyParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.APIKey, validation.Required),
	)
}

type ProfileLoginWithAPIKeyResult struct {
	// Information for the new profile, now remembered
	Profile *Profile `json:"profile"`
}

// Add a new profile by exchanging an OAuth authorization code.
// Used by the itch.io desktop app for OAuth login flow with PKCE.
//
// @name Profile.LoginWithOAuthCode
// @category Profile
// @caller client
type ProfileLoginWithOAuthCodeParams struct {
	// The authorization code from OAuth redirect
	Code string `json:"code"`

	// The PKCE code verifier (the original random string used to generate code_challenge)
	CodeVerifier string `json:"codeVerifier"`

	// The redirect URI that was used in the authorization request
	RedirectURI string `json:"redirectUri"`

	// The OAuth client ID used in the authorization request
	ClientID string `json:"clientId"`

	// Device information string
	//
	// @optional
	DeviceInfo string `json:"deviceInfo"`
}

func (p ProfileLoginWithOAuthCodeParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Code, validation.Required),
		validation.Field(&p.CodeVerifier, validation.Required),
		validation.Field(&p.RedirectURI, validation.Required),
		validation.Field(&p.ClientID, validation.Required),
	)
}

type ProfileLoginWithOAuthCodeResult struct {
	// Information for the new profile, now remembered
	Profile *Profile `json:"profile"`

	// Profile cookie for website
	Cookie map[string]string `json:"cookie"`
}

// Add a new profile by signing in from another device, for a client with
// no browser or keyboard. The server issues a code the user approves on
// their phone: the OAuth device grant (RFC 8628) with PKCE, ending in the
// same token exchange as @@ProfileLoginWithOAuthCodeParams.
//
// A @@ProfileLoginWithDeviceChallengeNotification carries the URL to show
// as a QR code and the user code to show under it, and is sent again with
// a new code whenever the previous one expires unanswered. Once the user
// approves, @@ProfileLoginWithDeviceRequestDeviceInfoParams asks what to
// tell the server about this device, then the request returns with the
// new profile. Cancel it with @@ProfileLoginWithDeviceCancelParams.
//
// @name Profile.LoginWithDevice
// @category Profile
// @tags Cancellable
// @caller client
type ProfileLoginWithDeviceParams struct {
	// ID that can be later used in @@ProfileLoginWithDeviceCancelParams
	ID string `json:"id"`

	// The OAuth client ID registered for the device grant
	ClientID string `json:"clientId"`
}

func (p ProfileLoginWithDeviceParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
		validation.Field(&p.ClientID, validation.Required),
	)
}

type ProfileLoginWithDeviceResult struct {
	// Information for the new profile, now remembered
	Profile *Profile `json:"profile"`

	// Profile cookie for website
	Cookie map[string]string `json:"cookie"`
}

// Cancel a pending @@ProfileLoginWithDeviceParams.
//
// @name Profile.LoginWithDevice.Cancel
// @category Profile
// @caller client
type ProfileLoginWithDeviceCancelParams struct {
	// The ID passed to @@ProfileLoginWithDeviceParams
	ID string `json:"id"`
}

func (p ProfileLoginWithDeviceCancelParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type ProfileLoginWithDeviceCancelResult struct {
	DidCancel bool `json:"didCancel"`
}

// Sent during @@ProfileLoginWithDeviceParams with what to put on screen.
// Show the URL as a link too, for people whose phone is this device.
//
// @name Profile.LoginWithDevice.Challenge
// @category Profile
type ProfileLoginWithDeviceChallengeNotification struct {
	// The ID passed to @@ProfileLoginWithDeviceParams
	ID string `json:"id"`
	// Consent page URL, to be rendered as a QR code
	URL string `json:"url"`
	// Short code to show under it; the consent page shows the same one
	UserCode string `json:"userCode"`
	// Seconds until this code expires and a new one is sent
	ExpiresIn int64 `json:"expiresIn"`
}

// Sent during @@ProfileLoginWithDeviceParams once the user has approved,
// just before the token exchange. Answer with an empty string, or refuse
// the request, to share nothing.
//
// @name Profile.LoginWithDevice.RequestDeviceInfo
// @category Profile
// @caller server
type ProfileLoginWithDeviceRequestDeviceInfoParams struct {
	// The ID passed to @@ProfileLoginWithDeviceParams
	ID string `json:"id"`
}

func (p ProfileLoginWithDeviceRequestDeviceInfoParams) Validate() error {
	return nil
}

type ProfileLoginWithDeviceRequestDeviceInfoResult struct {
	// Device information string, as in @@ProfileLoginWithOAuthCodeParams
	DeviceInfo string `json:"deviceInfo"`
}

// Ask the user to solve a captcha challenge
// Sent during @@ProfileLoginWithPasswordParams if certain
// conditions are met.
//
// @name Profile.RequestCaptcha
// @category Profile
// @caller server
type ProfileRequestCaptchaParams struct {
	// Address of page containing a recaptcha widget
	RecaptchaURL string `json:"recaptchaUrl"`
}

func (p ProfileRequestCaptchaParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.RecaptchaURL, validation.Required),
	)
}

type ProfileRequestCaptchaResult struct {
	// The response given by recaptcha after it's been filled
	RecaptchaResponse string `json:"recaptchaResponse"`
}

// Ask the user to provide a TOTP token.
// Sent during @@ProfileLoginWithPasswordParams if the user has
// two-factor authentication enabled.
//
// @name Profile.RequestTOTP
// @category Profile
// @caller server
type ProfileRequestTOTPParams struct {
}

func (p ProfileRequestTOTPParams) Validate() error {
	return nil
}

type ProfileRequestTOTPResult struct {
	// The TOTP code entered by the user
	Code string `json:"code"`
}

// Use saved login credentials to validate a profile.
//
// @name Profile.UseSavedLogin
// @category Profile
// @caller client
type ProfileUseSavedLoginParams struct {
	ProfileID int64 `json:"profileId"`
}

func (p ProfileUseSavedLoginParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
	)
}

type ProfileUseSavedLoginResult struct {
	// Information for the now validated profile
	Profile *Profile `json:"profile"`
}

// Forgets a remembered profile - it won't appear in the
// @@ProfileListParams results anymore.
//
// @name Profile.Forget
// @category Profile
// @caller client
type ProfileForgetParams struct {
	ProfileID int64 `json:"profileId"`
}

func (p ProfileForgetParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
	)
}

type ProfileForgetResult struct {
	// True if the profile did exist (and was successfully forgotten)
	Success bool `json:"success"`
}

// Stores some data associated to a profile, by key.
//
// @name Profile.Data.Put
// @category Profile
// @caller client
type ProfileDataPutParams struct {
	ProfileID int64  `json:"profileId"`
	Key       string `json:"key"`
	Value     string `json:"value"`
}

func (p ProfileDataPutParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Key, validation.Required),
		validation.Field(&p.Value, validation.Required),
	)
}

type ProfileDataPutResult struct {
}

// Retrieves some data associated to a profile, by key.
//
// @name Profile.Data.Get
// @category Profile
// @caller client
type ProfileDataGetParams struct {
	ProfileID int64  `json:"profileId"`
	Key       string `json:"key"`
}

func (p ProfileDataGetParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Key, validation.Required),
	)
}

type ProfileDataGetResult struct {
	// True if the value existed
	OK    bool   `json:"ok"`
	Value string `json:"value"`
}

//----------------------------------------------------------------------
// Search
//----------------------------------------------------------------------

// Searches for games.
//
// @deprecated Use Search.Local instead. It scopes games to the profile's library, and also returns the profile's owned bundles and collections.
//
// @name Search.Games
// @category Search
// @caller client
type SearchGamesParams struct {
	ProfileID int64 `json:"profileId"`

	Query string `json:"query"`
}

func (p SearchGamesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Query, validation.Required),
	)
}

type SearchGamesResult struct {
	Games []*itchio.Game `json:"games"`
}

// Searches for users.
//
// @deprecated Use Search.Local for local search. Search.Users mixes local results with an API request and is no longer used by the itch app.
//
// @name Search.Users
// @category Search
// @caller client
type SearchUsersParams struct {
	ProfileID int64 `json:"profileId"`

	Query string `json:"query"`
}

func (p SearchUsersParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Query, validation.Required),
	)
}

type SearchUsersResult struct {
	Users []*itchio.User `json:"users"`
}

// Searches butler's local database for games, bundles, and collections.
// Does not perform any API requests.
//
// Results are scoped to the given profile: games in the profile's library
// (owned, in an owned bundle, in one of their collections, on their
// dashboard, or installed), bundles the profile owns, and collections in
// the profile's collection list.
//
// @name Search.Local
// @category Search
// @caller client
type SearchLocalParams struct {
	// Profile whose library, bundles, and collections are searched
	ProfileID int64 `json:"profileId"`

	Query string `json:"query"`

	// What to search for. Everything, when empty or not specified.
	// @optional
	Types []SearchLocalKind `json:"types"`

	// Maximum number of results for each of the types searched, at most
	// 100. When not specified: 4 games, 3 bundles and 3 collections.
	// @optional
	Limit int64 `json:"limit"`
}

func (p SearchLocalParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Query, validation.Required),
		validation.Field(&p.Types, validation.Each(validation.Required, validation.In(SearchLocalKindList...))),
		validation.Field(&p.Limit, validation.Min(0), validation.Max(100)),
	)
}

type SearchLocalKind string

const (
	SearchLocalKindGames       SearchLocalKind = "games"
	SearchLocalKindBundles     SearchLocalKind = "bundles"
	SearchLocalKindCollections SearchLocalKind = "collections"
)

var SearchLocalKindList = []interface{}{
	SearchLocalKindGames,
	SearchLocalKindBundles,
	SearchLocalKindCollections,
}

type SearchLocalResult struct {
	// Games in the profile's library matching the query. Empty when
	// games were not searched for.
	Games []*itchio.Game `json:"games"`

	// Bundles owned by the profile matching the query. Empty when
	// bundles were not searched for.
	Bundles []*itchio.Bundle `json:"bundles"`

	// Collections in the profile's collection list matching the query.
	// Empty when collections were not searched for.
	Collections []*itchio.Collection `json:"collections"`
}

//----------------------------------------------------------------------
// Fetch
//----------------------------------------------------------------------

// Fetches information for an itch.io game.
//
// @name Fetch.Game
// @category Fetch
// @caller client
type FetchGameParams struct {
	// Identifier of game to look for
	GameID int64 `json:"gameId"`

	// Force an API request
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchGameParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
	)
}

func (p FetchGameParams) IsFresh() bool {
	return p.Fresh
}

type FetchGameResult struct {
	// Game info, null if the game is not known locally (yet)
	// @optional
	Game *itchio.Game `json:"game,omitempty"`

	// Marks that a request should be issued afterwards with 'Fresh' set
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchGameResult) SetStale(stale bool) {
	r.Stale = stale
}

type GameRecord struct {
	// Game ID
	ID int64 `json:"id"`

	// Game title
	Title string `json:"title"`

	// Game cover
	// @optional
	Cover string `json:"cover,omitempty"`

	// True if owned
	// @optional
	Owned bool `json:"owned,omitempty"`

	// Non-nil if installed (has caves)
	// @optional
	InstalledAt *time.Time `json:"installedAt,omitempty"`
}

// Fetches game records - owned, installed, in collection,
// with search, etc. Includes download key info, cave info, etc.
//
// @name Fetch.GameRecords
// @category Fetch
// @caller client
type FetchGameRecordsParams struct {
	// Profile to use to fetch game
	ProfileID int64 `json:"profileId"`

	// Source from which to fetch games
	Source GameRecordsSource `json:"source"`

	// Collection ID, required if `Source` is "collection"
	// @optional
	CollectionID int64 `json:"collectionId"`

	// Maximum number of games to return at a time
	// @optional
	Limit int64 `json:"limit"`

	// Games to skip
	// @optional
	Offset int64 `json:"offset"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters GameRecordsFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

type GameRecordsSource string

const (
	// Games for which the profile has a download key
	GameRecordsSourceOwned GameRecordsSource = "owned"
	// Games for which a cave exists (regardless of the profile)
	GameRecordsSourceInstalled GameRecordsSource = "installed"
	// Games authored by profile, or for whom profile is an admin of
	GameRecordsSourceProfile GameRecordsSource = "profile"
	// Games from a collection
	GameRecordsSourceCollection GameRecordsSource = "collection"
)

var GameRecordsSourceList = []interface{}{
	GameRecordsSourceOwned,
	GameRecordsSourceInstalled,
	GameRecordsSourceProfile,
	GameRecordsSourceCollection,
}

type GameRecordsFilters struct {
	// @optional
	Classification itchio.GameClassification `json:"classification"`
	// @optional
	Installed bool `json:"installed"`
	// @optional
	Owned bool `json:"owned"`

	// Only include games with a download tagged for this platform
	// ("windows", "linux", "osx"), or web-playable games ("web").
	// @optional
	Platform string `json:"platform"`

	// Only include games whose scanned platforms (see Game.ScannedPlatforms)
	// contain at least one of these entries (OR), e.g. "linux-arm64",
	// "rom:gba". Games that haven't been scanned yet never match. An empty
	// list applies no filter.
	// @optional
	ScannedPlatforms []string `json:"scannedPlatforms"`
}

func (p GameRecordsFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Classification, validation.In(GameClassificationList...)),
		validation.Field(&p.Platform, validation.In(GamePlatformFilterList...)),
		validation.Field(&p.ScannedPlatforms, validation.Each(validation.Required)),
	)
}

func (p FetchGameRecordsParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchGameRecordsParams) IsFresh() bool {
	return p.Fresh
}

func (p FetchGameRecordsParams) Validate() error {
	err := validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Filters),
		validation.Field(&p.Source, validation.Required, validation.In(GameRecordsSourceList...)),
	)
	if err != nil {
		return err
	}

	switch p.Source {
	case GameRecordsSourceOwned:
		return validation.ValidateStruct(&p,
			validation.Field(&p.SortBy, validation.In("acquiredAt", "title")),
		)
	case GameRecordsSourceProfile:
		return validation.ValidateStruct(&p,
			validation.Field(&p.SortBy, validation.In("title", "views", "downloads", "purchases")),
		)
	case GameRecordsSourceCollection:
		return validation.ValidateStruct(&p,
			validation.Field(&p.CollectionID, validation.Required),
			validation.Field(&p.SortBy, validation.In("default", "title")),
		)
	case GameRecordsSourceInstalled:
		return validation.ValidateStruct(&p,
			validation.Field(&p.SortBy, validation.In("lastTouched", "playTime", "title", "installedSize")),
		)
	}
	return nil
}

type FetchGameRecordsResult struct {
	// All the records that were fetched
	Records []GameRecord `json:"records"`

	// Marks that a request should be issued afterwards with 'Fresh' set
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchGameRecordsResult) SetStale(stale bool) {
	r.Stale = stale
}

// Fetches a download key
//
// @name Fetch.DownloadKey
// @category Fetch
// @caller client
type FetchDownloadKeyParams struct {
	DownloadKeyID int64 `json:"downloadKeyId"`

	ProfileID int64 `json:"profileId"`

	// Force an API request
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchDownloadKeyParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.DownloadKeyID, validation.Required),
		validation.Field(&p.ProfileID, validation.Required),
	)
}

func (p FetchDownloadKeyParams) IsFresh() bool {
	return p.Fresh
}

type FetchDownloadKeyResult struct {
	// Download key info, null if the profile owns no key for the game
	// @optional
	DownloadKey *itchio.DownloadKey `json:"downloadKey,omitempty"`

	// Marks that a request should be issued afterwards with 'Fresh' set
	// @optional
	Stale bool `json:"stale,omitempty"`
}

// Fetches multiple download keys
//
// @name Fetch.DownloadKeys
// @category Fetch
// @caller client
type FetchDownloadKeysParams struct {
	ProfileID int64 `json:"profileId"`

	// Number of items to skip
	// @optional
	Offset int64 `json:"offset"`

	// Max number of results per page (default = 5)
	// @optional
	Limit int64 `json:"limit"`

	// Filter results
	// @optional
	Filters FetchDownloadKeysFilter `json:"filters"`

	// Force an API request
	// @optional
	Fresh bool `json:"fresh"`
}

type FetchDownloadKeysFilter struct {
	// Return only download keys for given game
	// @optional
	GameID int64 `json:"gameId"`
}

func (p FetchDownloadKeysParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
	)
}

func (p FetchDownloadKeysParams) IsFresh() bool {
	return p.Fresh
}

type FetchDownloadKeysResult struct {
	// All the download keys found in the local DB.
	Items []*itchio.DownloadKey `json:"items"`

	// Whether the information was fetched from a stale cache,
	// and could warrant a refresh if online.
	// @optional
	Stale bool `json:"stale,omitempty"`
}

// Fetches uploads for an itch.io game
//
// @name Fetch.GameUploads
// @category Fetch
// @caller client
type FetchGameUploadsParams struct {
	// Identifier of the game whose uploads we should look for
	GameID int64 `json:"gameId"`

	// Only returns compatible uploads
	OnlyCompatible bool `json:"compatible"`

	// Force an API request
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchGameUploadsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
	)
}

func (p FetchGameUploadsParams) IsFresh() bool {
	return p.Fresh
}

type FetchGameUploadsResult struct {
	// List of uploads
	Uploads []*itchio.Upload `json:"uploads"`

	// Marks that a request should be issued
	// afterwards with 'Fresh' set
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchGameUploadsResult) SetStale(stale bool) {
	r.Stale = stale
}

// Fetches information for an itch.io user.
//
// @name Fetch.User
// @category Fetch
// @caller client
type FetchUserParams struct {
	// Identifier of the user to look for
	UserID int64 `json:"userId"`

	// Profile to use to look upser
	ProfileID int64 `json:"profileId"`

	// Force an API request
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchUserParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.UserID, validation.Required),
		validation.Field(&p.ProfileID, validation.Required),
	)
}

func (p FetchUserParams) IsFresh() bool {
	return p.Fresh
}

type FetchUserResult struct {
	// User info, null if the user is not known locally (yet)
	// @optional
	User *itchio.User `json:"user,omitempty"`

	// Marks that a request should be issued
	// afterwards with 'Fresh' set
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchUserResult) SetStale(stale bool) {
	r.Stale = stale
}

// Fetches the best current *locally cached* sale for a given
// game.
//
// @name Fetch.Sale
// @category Fetch
// @caller client
type FetchSaleParams struct {
	// Identifier of the game for which to look for a sale
	GameID int64 `json:"gameId"`
}

func (p FetchSaleParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
	)
}

type FetchSaleResult struct {
	// @optional
	Sale *itchio.Sale `json:"sale,omitempty"`
}

// Fetch a collection's title, gamesCount, etc.
// but not its games.
//
// @name Fetch.Collection
// @category Fetch
// @caller client
type FetchCollectionParams struct {
	// Profile to use to fetch collection
	ProfileID int64 `json:"profileId"`

	// Collection to fetch
	CollectionID int64 `json:"collectionId"`

	// Force an API request before replying.
	// Usually set after getting 'stale' in the response.
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchCollectionParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
	)
}

func (p FetchCollectionParams) IsFresh() bool {
	return p.Fresh
}

type FetchCollectionResult struct {
	// Collection info, null if the collection is not known locally (yet)
	// @optional
	Collection *itchio.Collection `json:"collection,omitempty"`

	// True if the info was from local DB and
	// it should be re-queried using "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchCollectionResult) SetStale(stale bool) {
	r.Stale = stale
}

// Fetches information about a collection and the games it
// contains.
//
// @name Fetch.Collection.Games
// @category Fetch
// @caller client
type FetchCollectionGamesParams struct {
	// Profile to use to fetch collection
	ProfileID int64 `json:"profileId"`

	// Identifier of the collection to look for
	CollectionID int64 `json:"collectionId"`

	// Maximum number of games to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters CollectionGamesFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

type CollectionGamesFilters struct {
	Installed bool `json:"installed"`

	// @optional
	Classification itchio.GameClassification `json:"classification"`

	// Only include games with a download tagged for this platform
	// ("windows", "linux", "osx"), or web-playable games ("web").
	// @optional
	Platform string `json:"platform"`

	// Only include games whose scanned platforms (see Game.ScannedPlatforms)
	// contain at least one of these entries (OR), e.g. "linux-arm64",
	// "rom:gba". Games that haven't been scanned yet never match. An empty
	// list applies no filter.
	// @optional
	ScannedPlatforms []string `json:"scannedPlatforms"`
}

func (p CollectionGamesFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Classification, validation.In(GameClassificationList...)),
		validation.Field(&p.Platform, validation.In(GamePlatformFilterList...)),
		validation.Field(&p.ScannedPlatforms, validation.Each(validation.Required)),
	)
}

func (p FetchCollectionGamesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.Filters),
		validation.Field(&p.SortBy, validation.In("default", "title")),
	)
}

func (p FetchCollectionGamesParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchCollectionGamesParams) GetLimit() int64 {
	return p.Limit
}

func (p FetchCollectionGamesParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchCollectionGamesParams) IsFresh() bool {
	return p.Fresh
}

type FetchCollectionGamesResult struct {
	// Requested games for this collection
	Items []*itchio.CollectionGame `json:"items"`

	// Use to fetch the next 'page' of results
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with 'Fresh'
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchCollectionGamesResult) SetStale(stale bool) {
	r.Stale = stale
}

// Lists collections for a profile. Does not contain
// games.
//
// @name Fetch.ProfileCollections
// @category Fetch
// @caller client
type FetchProfileCollectionsParams struct {
	// Profile for which to fetch collections
	ProfileID int64 `json:"profileId"`

	// Maximum number of collections to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows collection titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`

	// When set, every returned collection has `hasGame` filled in
	// for this game. This always asks the API, regardless of `fresh`.
	// @optional
	GameID int64 `json:"gameId"`
}

func (p FetchProfileCollectionsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.SortBy, validation.In("updatedAt", "title")),
	)
}

func (p FetchProfileCollectionsParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchProfileCollectionsParams) GetLimit() int64 {
	return p.Limit
}

func (p FetchProfileCollectionsParams) IsFresh() bool {
	return p.Fresh
}

type FetchProfileCollectionsResult struct {
	// Collections belonging to the profile
	Items []*itchio.Collection `json:"items"`

	// Used to fetch the next page
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchProfileCollectionsResult) SetStale(stale bool) {
	r.Stale = stale
}

// @name Fetch.ProfileGames
// @category Fetch
// @caller client
type FetchProfileGamesParams struct {
	// Profile for which to fetch games
	ProfileID int64 `json:"profileId"`

	// Maximum number of items to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters ProfileGameFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

type ProfileGameFilters struct {
	// "draft" or "published"; absent means both
	// @optional
	Visibility string `json:"visibility"`

	// "paid" or "free"; absent means both
	// @optional
	PaidStatus string `json:"paidStatus"`
}

func (p ProfileGameFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Visibility, validation.In("draft", "published")),
		validation.Field(&p.PaidStatus, validation.In("paid", "free")),
	)
}

func (p FetchProfileGamesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.SortBy, validation.In("default", "title", "views", "downloads", "purchases")),
		validation.Field(&p.Filters),
	)
}

func (p FetchProfileGamesParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchProfileGamesParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchProfileGamesParams) GetLimit() int64 {
	return p.Limit
}

func (p FetchProfileGamesParams) IsFresh() bool {
	return p.Fresh
}

type ProfileGame struct {
	Game *itchio.Game `json:"game"`

	ViewsCount     int64 `json:"viewsCount"`
	DownloadsCount int64 `json:"downloadsCount"`
	PurchasesCount int64 `json:"purchasesCount"`

	Published bool `json:"published"`
}

type FetchProfileGamesResult struct {
	// Profile games
	Items []*ProfileGame `json:"items"`

	// Used to fetch the next page
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchProfileGamesResult) SetStale(stale bool) {
	r.Stale = stale
}

// @name Fetch.ProfileOwnedKeys
// @category Fetch
// @caller client
type FetchProfileOwnedKeysParams struct {
	// Profile to use to fetch game
	ProfileID int64 `json:"profileId"`

	// Maximum number of owned keys to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters ProfileOwnedKeysFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

type ProfileOwnedKeysFilters struct {
	Installed bool `json:"installed"`

	// @optional
	Classification itchio.GameClassification `json:"classification"`

	// Only include games with a download tagged for this platform
	// ("windows", "linux", "osx"), or web-playable games ("web").
	// @optional
	Platform string `json:"platform"`

	// Only include games whose scanned platforms (see Game.ScannedPlatforms)
	// contain at least one of these entries (OR), e.g. "linux-arm64",
	// "rom:gba". Games that haven't been scanned yet never match. An empty
	// list applies no filter.
	// @optional
	ScannedPlatforms []string `json:"scannedPlatforms"`
}

func (p ProfileOwnedKeysFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Classification, validation.In(GameClassificationList...)),
		validation.Field(&p.Platform, validation.In(GamePlatformFilterList...)),
		validation.Field(&p.ScannedPlatforms, validation.Each(validation.Required)),
	)
}

func (p FetchProfileOwnedKeysParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Filters),
		validation.Field(&p.SortBy, validation.In("acquiredAt", "title")),
	)
}

func (p FetchProfileOwnedKeysParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchProfileOwnedKeysParams) IsFresh() bool {
	return p.Fresh
}

func (p FetchProfileOwnedKeysParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchProfileOwnedKeysParams) GetLimit() int64 {
	return p.Limit
}

type FetchProfileOwnedKeysResult struct {
	// Download keys fetched for profile
	Items []*itchio.DownloadKey `json:"items"`

	// Used to fetch the next page
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchProfileOwnedKeysResult) SetStale(stale bool) {
	r.Stale = stale
}

// Lists bundles owned by a profile.
//
// @name Fetch.ProfileOwnedBundles
// @category Fetch
// @caller client
type FetchProfileOwnedBundlesParams struct {
	// Profile to use to fetch bundle keys
	ProfileID int64 `json:"profileId"`

	// Maximum number of bundle keys to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows bundle titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchProfileOwnedBundlesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.SortBy, validation.In("acquiredAt", "title", "updatedAt", "gamesCount")),
	)
}

func (p FetchProfileOwnedBundlesParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchProfileOwnedBundlesParams) IsFresh() bool {
	return p.Fresh
}

func (p FetchProfileOwnedBundlesParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchProfileOwnedBundlesParams) GetLimit() int64 {
	return p.Limit
}

type FetchProfileOwnedBundlesResult struct {
	// Bundle keys fetched for profile (deduped by bundle id)
	Items []*itchio.BundleKey `json:"items"`

	// Used to fetch the next page
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchProfileOwnedBundlesResult) SetStale(stale bool) {
	r.Stale = stale
}

// Lists the games inside a bundle the current profile owns.
//
// @name Fetch.BundleGames
// @category Fetch
// @caller client
type FetchBundleGamesParams struct {
	// Profile to use to fetch bundle
	ProfileID int64 `json:"profileId"`

	// Identifier of the bundle to fetch games for
	BundleID int64 `json:"bundleId"`

	// Maximum number of games to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// Criterion to sort by
	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters BundleGamesFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

type BundleGamesFilters struct {
	Installed bool `json:"installed"`

	// @optional
	Classification itchio.GameClassification `json:"classification"`

	// Only include games with a download tagged for this platform
	// ("windows", "linux", "osx"), or web-playable games ("web").
	// @optional
	Platform string `json:"platform"`

	// Only include games whose scanned platforms (see Game.ScannedPlatforms)
	// contain at least one of these entries (OR), e.g. "linux-arm64",
	// "rom:gba". Games that haven't been scanned yet never match. An empty
	// list applies no filter.
	// @optional
	ScannedPlatforms []string `json:"scannedPlatforms"`
}

func (p BundleGamesFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Classification, validation.In(GameClassificationList...)),
		validation.Field(&p.Platform, validation.In(GamePlatformFilterList...)),
		validation.Field(&p.ScannedPlatforms, validation.Each(validation.Required)),
	)
}

// Accepted values for the platform filter on games listings.
var GamePlatformFilterList = []interface{}{
	"windows",
	"linux",
	"osx",
	"web",
}

func (p FetchBundleGamesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.BundleID, validation.Required),
		validation.Field(&p.Filters),
		validation.Field(&p.SortBy, validation.In("default", "title")),
	)
}

func (p FetchBundleGamesParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchBundleGamesParams) IsFresh() bool {
	return p.Fresh
}

func (p FetchBundleGamesParams) GetCursor() Cursor {
	return p.Cursor
}

func (p FetchBundleGamesParams) GetLimit() int64 {
	return p.Limit
}

type FetchBundleGamesResult struct {
	// Requested games for this bundle
	Items []*itchio.BundleGame `json:"items"`

	// Used to fetch the next page
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchBundleGamesResult) SetStale(stale bool) {
	r.Stale = stale
}

// Returns whether a profile owns a particular game, either directly
// (via a download key) or indirectly (via a bundle key). Local-only:
// never performs HTTP I/O.
//
// @name Fetch.GameOwnership
// @category Fetch
// @caller client
type FetchGameOwnershipParams struct {
	// Profile to check ownership against
	ProfileID int64 `json:"profileId"`

	// Identifier of the game to check
	GameID int64 `json:"gameId"`
}

func (p FetchGameOwnershipParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.GameID, validation.Required),
	)
}

func (p FetchGameOwnershipParams) GetProfileID() int64 {
	return p.ProfileID
}

type FetchGameOwnershipResult struct {
	// True if the profile owns the game directly or via a bundle
	Owned bool `json:"owned"`

	// Set when ownership comes from a materialized download key
	// @optional
	DownloadKeyID int64 `json:"downloadKeyId,omitempty"`

	// Set when ownership is derived from a bundle key
	// @optional
	BundleID int64 `json:"bundleId,omitempty"`

	// How the profile owns the game; empty when not owned
	// @optional
	Source GameOwnershipSource `json:"source,omitempty"`

	// True when the cached ownership answer may be out of date
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchGameOwnershipResult) SetStale(stale bool) {
	r.Stale = stale
}

// How a profile owns a game
type GameOwnershipSource string

const (
	// Owned via a materialized download key
	GameOwnershipSourceDownloadKey GameOwnershipSource = "download_key"
	// Owned via a bundle key (download key not claimed yet)
	GameOwnershipSourceBundle GameOwnershipSource = "bundle"
)

// Reports/refreshes the profile-wide bundle ownership sync status.
// Returns only counts; does not return bundle game rows.
//
// @name Fetch.ProfileBundleOwnerships
// @category Fetch
// @caller client
type FetchProfileBundleOwnershipsParams struct {
	// Profile to sync bundle game ownership for
	ProfileID int64 `json:"profileId"`

	// If set, will force fresh data
	// @optional
	Fresh bool `json:"fresh"`
}

func (p FetchProfileBundleOwnershipsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
	)
}

func (p FetchProfileBundleOwnershipsParams) GetProfileID() int64 {
	return p.ProfileID
}

func (p FetchProfileBundleOwnershipsParams) IsFresh() bool {
	return p.Fresh
}

type FetchProfileBundleOwnershipsResult struct {
	// Number of owned bundles whose membership has been synced locally
	SyncedBundles int64 `json:"syncedBundles"`

	// Total number of distinct bundles owned by this profile
	TotalBundles int64 `json:"totalBundles"`

	// If true, re-issue request with "Fresh"
	// @optional
	Stale bool `json:"stale,omitempty"`
}

func (r *FetchProfileBundleOwnershipsResult) SetStale(stale bool) {
	r.Stale = stale
}

// @name Fetch.Commons
// @category Fetch
// @caller client
type FetchCommonsParams struct {
	// When set, each cave summary carries this profile's interaction summary.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p FetchCommonsParams) Validate() error {
	return nil
}

type FetchCommonsResult struct {
	DownloadKeys     []*DownloadKeySummary     `json:"downloadKeys"`
	Caves            []*CaveSummary            `json:"caves"`
	InstallLocations []*InstallLocationSummary `json:"installLocations"`
}

type DownloadKeySummary struct {
	// Site-wide unique identifier generated by itch.io
	ID int64 `json:"id"`

	// Identifier of the game to which this download key grants access
	GameID int64 `json:"gameId"`

	// Date this key was created at (often coincides with purchase time)
	// @optional
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

type CaveSummary struct {
	ID string `json:"id"`

	GameID int64 `json:"gameId"`

	// Null if the cave was never played
	// @optional
	LastTouchedAt *time.Time `json:"lastTouchedAt,omitempty"`
	SecondsRun    int64      `json:"secondsRun"`
	InstalledSize int64      `json:"installedSize"`

	// Play time observed on this device for this install, regardless of
	// whether gameplay-session sync succeeded. Not attributable to an
	// account and never summed with server-confirmed totals.
	// @optional
	LocalSecondsRun int64 `json:"localSecondsRun,omitempty"`
	// Last time a game was observed running on this device for this install
	// @optional
	LocalLastRunAt *time.Time `json:"localLastRunAt,omitempty"`

	// Profile-scoped play time, omitted when nothing has been synced yet.
	// @optional
	Interaction *UserGameInteraction `json:"interaction,omitempty"`
}

// A Cave corresponds to an "installed item" for a game.
//
// It maps one-to-one with an upload. There might be 0, 1, or several
// caves for a given game. Multiple caves for a single game is a rare-ish
// case (single-page bundles, bonus content) but one that should be handled.
type Cave struct {
	// Unique identifier of this cave (UUID)
	ID string `json:"id"`

	// Game that's installed in this cave
	Game *itchio.Game `json:"game"`
	// Upload that's installed in this cave
	Upload *itchio.Upload `json:"upload"`
	// Build that's installed in this cave, if the upload is wharf-powered
	// @optional
	Build *itchio.Build `json:"build,omitempty"`

	// Stats about cave usage and first install
	Stats *CaveStats `json:"stats"`
	// Information about where the cave is installed, how much space it takes up etc.
	InstallInfo *CaveInstallInfo `json:"installInfo"`

	// Profile-scoped play time, omitted when nothing has been synced yet.
	// @optional
	Interaction *UserGameInteraction `json:"interaction,omitempty"`
}

// CaveStats contains stats about cave usage and first install
type CaveStats struct {
	// Time the cave was first installed, null while the install is still pending
	// @optional
	InstalledAt *time.Time `json:"installedAt,omitempty"`
	// Null if the cave was never played
	// @optional
	LastTouchedAt *time.Time `json:"lastTouchedAt,omitempty"`
	SecondsRun    int64      `json:"secondsRun"`

	// Play time observed on this device for this install, regardless of
	// whether gameplay-session sync succeeded. Not attributable to an
	// account and never summed with server-confirmed totals.
	// @optional
	LocalSecondsRun int64 `json:"localSecondsRun,omitempty"`
	// Last time a game was observed running on this device for this install
	// @optional
	LocalLastRunAt *time.Time `json:"localLastRunAt,omitempty"`
}

// CaveInstallInfo contains information about where the cave is installed, how
// much space it takes up, etc.
type CaveInstallInfo struct {
	// Size the cave takes up - or at least, size it took up when we finished
	// installing it. Does not include files generated by the game in the install folder.
	InstalledSize int64 `json:"installedSize"`
	// Name of the install location for this cave. This may change if the cave
	// is moved.
	InstallLocation string `json:"installLocation"`
	// Absolute path to the install folder
	InstallFolder string `json:"installFolder"`
	// If true, this cave is ignored while checking for updates
	// @optional
	Pinned bool `json:"pinned,omitempty"`
}

// Per-cave launch settings that override global preferences.
type CaveSettings struct {
	// Overrides the global sandbox enabled/disabled preference.
	// nil = inherit global, true = force on, false = force off
	// @optional
	Sandbox *bool `json:"sandbox,omitempty"`

	// Override sandbox runner type (bubblewrap, firejail, fuji, auto).
	// @optional
	SandboxType *SandboxType `json:"sandboxType,omitempty"`

	// Override network restriction within the sandbox.
	// @optional
	SandboxNoNetwork *bool `json:"sandboxNoNetwork,omitempty"`

	// Override allowed environment variables within the sandbox.
	// @optional
	SandboxAllowEnv *[]string `json:"sandboxAllowEnv,omitempty"`

	// Command template applied to native launches. Use %command% as a standalone
	// token to place the resolved game command. Without it, tokens are appended
	// as arguments to the resolved command.
	// @optional
	CommandTemplate string `json:"commandTemplate,omitempty"`

	// Preferred launch target for this game, skipping the target picker.
	// Matched against manifest action names first, then against target
	// paths (relative to the install folder); the first match wins. If it
	// matches no target (e.g. it went stale after a game update), the
	// normal selection behavior applies.
	// @optional
	LaunchTarget string `json:"launchTarget,omitempty"`

	// Name of the runner to launch this game through, one of those its
	// launch target lists (see @@LaunchRunner). If a target that needs a
	// runner doesn't list it (e.g. the runner was uninstalled), the
	// launch fails with CodeLaunchRunnerNotAvailable. It has no effect on
	// a target that lists no runners.
	// @optional
	Runner string `json:"runner,omitempty"`
}

type InstallLocationSummary struct {
	// Unique identifier for this install location
	ID string `json:"id"`
	// Absolute path on disk for this install location
	Path string `json:"path"`
	// Information about the size used and available at this install location.
	// Sizes that could not be determined are -1.
	SizeInfo *InstallLocationSizeInfo `json:"sizeInfo"`
}

type InstallLocationSizeInfo struct {
	// Number of bytes used by caves installed in this location
	InstalledSize int64 `json:"installedSize"`
	// Free space at this location (depends on the partition/disk on which
	// it is), or a negative value if we can't find it
	FreeSize int64 `json:"freeSize"`
	// Total space of this location (depends on the partition/disk on which
	// it is), or a negative value if we can't find it
	TotalSize int64 `json:"totalSize"`
}

// Retrieve info for all caves.
//
// @name Fetch.Caves
// @category Fetch
// @caller client
type FetchCavesParams struct {
	// Maximum number of caves to return at a time.
	// @optional
	Limit int64 `json:"limit"`

	// When specified only shows game titles that contain this string
	// @optional
	Search string `json:"search"`

	// @optional
	SortBy string `json:"sortBy"`

	// Filters
	// @optional
	Filters CavesFilters `json:"filters"`

	// @optional
	Reverse bool `json:"reverse"`

	// Used for pagination, if specified
	// @optional
	Cursor Cursor `json:"cursor"`

	// When set, play-time sorting and filtering use this profile's account
	// instead of the unscoped cave columns, and each cave carries its
	// interaction summary.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

type CavesFilters struct {
	// @optional
	Classification itchio.GameClassification `json:"classification"`

	// @optional
	GameID int64 `json:"gameId"`

	// @optional
	InstallLocationID string `json:"installLocationId"`

	// When true, only return caves that have never been played
	// @optional
	NeverPlayed bool `json:"neverPlayed"`
}

func (p CavesFilters) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Classification, validation.In(GameClassificationList...)),
	)
}

func (p FetchCavesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Filters),
		validation.Field(&p.SortBy, validation.In("lastTouched", "playTime", "title", "installedSize", "installedAt")),
	)
}

func (p FetchCavesParams) GetLimit() int64 {
	return p.Limit
}

func (p FetchCavesParams) GetCursor() Cursor {
	return p.Cursor
}

type FetchCavesResult struct {
	Items []*Cave `json:"items"`

	// Use to fetch the next 'page' of results
	// @optional
	NextCursor Cursor `json:"nextCursor,omitempty"`
}

// Retrieve info on a cave by ID.
//
// @name Fetch.Cave
// @category Fetch
// @caller client
type FetchCaveParams struct {
	CaveID string `json:"caveId"`

	// When set, the cave carries this profile's interaction summary.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p FetchCaveParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type FetchCaveResult struct {
	// Cave info, null if there is no cave with the given ID
	// @optional
	Cave *Cave `json:"cave,omitempty"`
}

// Play time and last run info for a game, as seen by one itch.io account.
// Cached from the itch.io session API; the same for every cave of the game.
type UserGameInteraction struct {
	// itch.io user the summary belongs to
	UserID int64 `json:"userId"`
	// Game the summary is for
	GameID int64 `json:"gameId"`
	// Total play time in seconds, as confirmed by the server
	SecondsRun int64 `json:"secondsRun"`
	// Last time the user ran the game, null if never
	// @optional
	LastRunAt *time.Time `json:"lastRunAt,omitempty"`
	// When butler last received this summary from the server
	// @optional
	SyncedAt *time.Time `json:"syncedAt,omitempty"`
}

// Fetch the play time summary for a game, as seen by a profile's account.
//
// @name Fetch.GameInteraction
// @category Fetch
// @caller client
type FetchGameInteractionParams struct {
	// Profile whose account's interaction to fetch
	ProfileID int64 `json:"profileId"`

	// Game to fetch the interaction for
	GameID int64 `json:"gameId"`

	// When true, refresh from the itch.io API before returning
	// @optional
	Fresh bool `json:"fresh,omitempty"`
}

func (p FetchGameInteractionParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.GameID, validation.Required),
	)
}

type FetchGameInteractionResult struct {
	// The cached interaction, omitted if none has been synced yet
	// @optional
	Interaction *UserGameInteraction `json:"interaction,omitempty"`

	// True when no interaction is cached locally
	// @optional
	Stale bool `json:"stale,omitempty"`
}

// Mark all local data as stale.
//
// @name Fetch.ExpireAll
// @category Fetch
// @caller client
type FetchExpireAllParams struct{}

func (p FetchExpireAllParams) Validate() error {
	return nil
}

type FetchExpireAllResult struct{}

//----------------------------------------------------------------------
// Collections
//----------------------------------------------------------------------

// Creates a collection owned by the profile's user.
//
// @name Collections.Create
// @category Collections
// @caller client
type CollectionsCreateParams struct {
	// Profile to create the collection as
	ProfileID int64 `json:"profileId"`

	// Title of the collection. Defaults to "<username>'s Collection" when empty.
	// @optional
	Title string `json:"title"`

	// Whether the collection is hidden from everyone but its editors
	// @optional
	Private bool `json:"private"`

	// HTML description shown on the collection page
	// @optional
	Description string `json:"description"`

	// How games are displayed. Defaults to "list" when a blurb is
	// given, "grid" otherwise.
	// @optional
	Layout itchio.CollectionLayout `json:"layout"`

	// A game to add to the collection right away
	// @optional
	GameID int64 `json:"gameId"`

	// HTML blurb for that game. Only used together with gameId.
	// @optional
	Blurb string `json:"blurb"`
}

func (p CollectionsCreateParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Layout, validation.In(itchio.CollectionLayoutGrid, itchio.CollectionLayoutList)),
	)
}

type CollectionsCreateResult struct {
	// The newly created collection
	Collection *itchio.Collection `json:"collection"`
}

// Changes a collection's title, description, visibility, layout, or
// whether it is shown on the profile. Fields that are omitted are
// left unchanged.
//
// @name Collections.Update
// @category Collections
// @caller client
type CollectionsUpdateParams struct {
	// Profile to edit the collection as
	ProfileID int64 `json:"profileId"`

	// Collection to edit
	CollectionID int64 `json:"collectionId"`

	// New title
	// @optional
	Title *string `json:"title,omitempty"`

	// New HTML description. An empty string clears it.
	// @optional
	Description *string `json:"description,omitempty"`

	// Whether the collection is hidden from everyone but its editors
	// @optional
	Private *bool `json:"private,omitempty"`

	// How games are displayed
	// @optional
	Layout *itchio.CollectionLayout `json:"layout,omitempty"`

	// Whether the collection is shown on the profile's user page
	// @optional
	OnProfile *bool `json:"onProfile,omitempty"`
}

func (p CollectionsUpdateParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.Layout, validation.In(itchio.CollectionLayoutGrid, itchio.CollectionLayoutList)),
	)
}

type CollectionsUpdateResult struct {
	// The collection after the update
	Collection *itchio.Collection `json:"collection"`
}

// Deletes a collection and everything in it.
//
// @name Collections.Delete
// @category Collections
// @caller client
type CollectionsDeleteParams struct {
	// Profile to delete the collection as
	ProfileID int64 `json:"profileId"`

	// Collection to delete
	CollectionID int64 `json:"collectionId"`
}

func (p CollectionsDeleteParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
	)
}

type CollectionsDeleteResult struct{}

// Adds a game to the end of a collection. Adding a game that is
// already in the collection returns the existing entry.
//
// @name Collections.AddGame
// @category Collections
// @caller client
type CollectionsAddGameParams struct {
	// Profile to edit the collection as
	ProfileID int64 `json:"profileId"`

	// Collection to add the game to
	CollectionID int64 `json:"collectionId"`

	// Game to add
	GameID int64 `json:"gameId"`

	// HTML blurb shown next to the game in "list" layout
	// @optional
	Blurb string `json:"blurb"`
}

func (p CollectionsAddGameParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.GameID, validation.Required),
	)
}

type CollectionsAddGameResult struct {
	// The game's entry in the collection
	CollectionGame *itchio.CollectionGame `json:"collectionGame"`
}

// Removes a game from a collection.
//
// @name Collections.RemoveGame
// @category Collections
// @caller client
type CollectionsRemoveGameParams struct {
	// Profile to edit the collection as
	ProfileID int64 `json:"profileId"`

	// Collection to remove the game from
	CollectionID int64 `json:"collectionId"`

	// Game to remove
	GameID int64 `json:"gameId"`
}

func (p CollectionsRemoveGameParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.GameID, validation.Required),
	)
}

type CollectionsRemoveGameResult struct {
	// False if the game was not in the collection to begin with
	Removed bool `json:"removed"`
}

// Edits a game's entry in a collection.
//
// @name Collections.UpdateGame
// @category Collections
// @caller client
type CollectionsUpdateGameParams struct {
	// Profile to edit the collection as
	ProfileID int64 `json:"profileId"`

	// Collection the game is in
	CollectionID int64 `json:"collectionId"`

	// Game whose entry to edit
	GameID int64 `json:"gameId"`

	// New HTML blurb. An empty string clears it, omitting it leaves
	// it unchanged.
	// @optional
	Blurb *string `json:"blurb,omitempty"`
}

func (p CollectionsUpdateGameParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.GameID, validation.Required),
	)
}

type CollectionsUpdateGameResult struct {
	// The game's entry in the collection after the update
	CollectionGame *itchio.CollectionGame `json:"collectionGame"`
}

// Sets the order of the games in a collection, optionally removing
// some games at the same time.
//
// @name Collections.OrderGames
// @category Collections
// @caller client
type CollectionsOrderGamesParams struct {
	// Profile to edit the collection as
	ProfileID int64 `json:"profileId"`

	// Collection to reorder
	CollectionID int64 `json:"collectionId"`

	// Game IDs in the desired order, the first one is shown first.
	// Up to 500 games.
	GameIDs []int64 `json:"gameIds"`

	// Games to remove from the collection before ordering
	// @optional
	RemoveGameIDs []int64 `json:"removeGameIds,omitempty"`
}

func (p CollectionsOrderGamesParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.CollectionID, validation.Required),
		validation.Field(&p.GameIDs, validation.Length(0, 500)),
	)
}

type CollectionsOrderGamesResult struct{}

//----------------------------------------------------------------------
// Game
//----------------------------------------------------------------------

// Finds uploads compatible with the current runtime, for a given game.
//
// @name Game.FindUploads
// @category Install
// @caller client
type GameFindUploadsParams struct {
	// Which game to find uploads for
	Game *itchio.Game `json:"game"`

	// Profile to scope bundle ownership materialization to (this endpoint
	// has install intent, so it may claim a download key for a bundle-owned
	// game). When zero, falls back to any suitable profile.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p GameFindUploadsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Game, validation.Required),
	)
}

type GameFindUploadsResult struct {
	// A list of uploads that were found to be compatible.
	Uploads []*itchio.Upload `json:"uploads"`
}

//----------------------------------------------------------------------
// Install
//----------------------------------------------------------------------

// Registers an existing, ready-to-run folder as an installed item without
// downloading or copying its contents. Adoption transfers management of the
// entire folder to butler: uninstalling the resulting cave deletes the folder
// and all of its contents.
//
// @name Install.Adopt
// @category Install
// @caller client
type InstallAdoptParams struct {
	GameID   int64 `json:"gameId"`
	UploadID int64 `json:"uploadId"`

	// Exact build represented by the folder, including a historical build.
	// When omitted for a wharf upload, the upload's latest advertised build is
	// used.
	// @optional
	BuildID int64 `json:"buildId,omitempty"`

	InstallLocationID string `json:"installLocationId"`
	// A single folder name directly beneath the install location.
	InstallFolderName string `json:"installFolderName"`

	// Profile to use when resolving access to the game. When zero, falls back
	// to any suitable profile.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p InstallAdoptParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
		validation.Field(&p.UploadID, validation.Required),
		validation.Field(&p.InstallLocationID, validation.Required),
		validation.Field(&p.InstallFolderName, validation.Required),
	)
}

type InstallAdoptResult struct {
	Cave *Cave `json:"cave"`
}

// Queues an install operation to be later performed
// via @@InstallPerformParams.
//
// @name Install.Queue
// @category Install
// @caller client
type InstallQueueParams struct {
	// ID of the cave to perform the install for.
	// If not specified, will create a new cave.
	// @optional
	CaveID string `json:"caveId"`

	// If unspecified, will default to 'install'
	// @optional
	Reason DownloadReason `json:"reason"`

	// If CaveID is not specified, ID of an install location
	// to install to.
	// @optional
	InstallLocationID string `json:"installLocationId"`

	// If set, InstallFolder can be set and no cave
	// record will be read or modified
	// @optional
	NoCave bool `json:"noCave"`

	// When NoCave is set, exactly where to install
	// @optional
	InstallFolder string `json:"installFolder"`

	// Which game to install.
	//
	// If unspecified and caveId is specified, the same game will be used.
	// @optional
	Game *itchio.Game `json:"game,omitempty"`

	// Which upload to install.
	//
	// If unspecified and caveId is specified, the same upload will be used.
	// @optional
	Upload *itchio.Upload `json:"upload,omitempty"`

	// Which build to install
	//
	// If unspecified and caveId is specified, the same build will be used.
	// @optional
	Build *itchio.Build `json:"build,omitempty"`

	// If true, do not run windows installers, just extract
	// whatever to the install folder.
	// @optional
	IgnoreInstallers bool `json:"ignoreInstallers,omitempty"`

	// A folder that butler can use to store temporary files, like
	// partial downloads, checkpoint files, etc.
	// @optional
	StagingFolder string `json:"stagingFolder"`

	// If set, and the install operation is successfully disambiguated,
	// will queue it as a download for butler to drive.
	// See @@DownloadsDriveParams.
	// @optional
	QueueDownload bool `json:"queueDownload"`

	// Don't run install prepare (assume we can just run it at perform time)
	// @optional
	FastQueue bool `json:"fastQueue"`

	// Profile to attribute the install to. Used to scope bundle ownership
	// materialization (so a bundle-owned game is claimed against the profile
	// that the renderer reported as owning it). Optional; when zero,
	// resolution falls back to the legacy "any suitable profile" behavior.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p InstallQueueParams) Validate() error {
	return nil
}

type InstallQueueResult struct {
	ID     string         `json:"id"`
	Reason DownloadReason `json:"reason"`
	CaveID string         `json:"caveId"`
	Game   *itchio.Game   `json:"game"`
	Upload *itchio.Upload `json:"upload"`
	// Build that will be installed, null for non-wharf uploads
	// @optional
	Build             *itchio.Build `json:"build,omitempty"`
	InstallFolder     string        `json:"installFolder"`
	StagingFolder     string        `json:"stagingFolder"`
	InstallLocationID string        `json:"installLocationId"`
}

// @deprecated Install.Plan can take a long time calculating space requirements and can't be canceled. Use Install.GetUploads to quickly list available uploads, then Install.PlanUpload to calculate extraction details for a specific upload (with cancellation support).
//
// @name Install.Plan
// @category Install
// @caller client
type InstallPlanParams struct {
	GameID int64 `json:"gameId"`
	// @optional
	DownloadSessionID string `json:"downloadSessionId"`
	// @optional
	UploadID int64 `json:"uploadId"`

	// Profile to scope bundle ownership materialization to (this endpoint
	// has install intent, so it may claim a download key for a bundle-owned
	// game). When zero, falls back to any suitable profile.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p InstallPlanParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
	)
}

type InstallPlanResult struct {
	Game    *itchio.Game     `json:"game"`
	Uploads []*itchio.Upload `json:"uploads"`
	// Null when the game has no compatible uploads
	// @optional
	Info *InstallPlanInfo `json:"info,omitempty"`
}

// Returns the list of available uploads for a game, narrowed by platform/format.
// This is the fast part of install planning (no file I/O).
//
// @name Install.GetUploads
// @category Install
// @caller client
type InstallGetUploadsParams struct {
	GameID int64 `json:"gameId"`

	// Profile to scope bundle ownership materialization to (this endpoint
	// has install intent, so it may claim a download key for a bundle-owned
	// game). When zero, falls back to any suitable profile.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
}

func (p InstallGetUploadsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.GameID, validation.Required),
	)
}

type InstallGetUploadsResult struct {
	Game    *itchio.Game     `json:"game"`
	Uploads []*itchio.Upload `json:"uploads"`

	// Uploads that were filtered out as not compatible with the current
	// runtime — untagged, or tagged for other platforms. They can still be
	// installed by explicitly passing them to @@InstallQueueParams.
	// @optional
	IncompatibleUploads []*itchio.Upload `json:"incompatibleUploads,omitempty"`
}

// Returns installer type and disk usage info for a specific upload.
// This is the slow part of install planning (network I/O + file inspection).
//
// @name Install.PlanUpload
// @category Install
// @caller client
type InstallPlanUploadParams struct {
	// ID for cancellation support. If provided, can be cancelled via Install.Cancel
	// @optional
	ID string `json:"id"`

	UploadID int64 `json:"uploadId"`
	// @optional
	DownloadSessionID string `json:"downloadSessionId"`
}

func (p InstallPlanUploadParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.UploadID, validation.Required),
	)
}

type InstallPlanUploadResult struct {
	Info *InstallPlanInfo `json:"info"`
}

type InstallPlanInfo struct {
	Upload *itchio.Upload `json:"upload"`
	// Null for non-wharf uploads
	// @optional
	Build *itchio.Build `json:"build,omitempty"`
	Type  string        `json:"type"`
	// Null when planning failed before disk usage could be assessed
	// (see Error / ErrorCode)
	// @optional
	DiskUsage *DiskUsageInfo `json:"diskUsage,omitempty"`

	// @optional
	Error string `json:"error,omitempty"`
	// @optional
	ErrorMessage string `json:"errorMessage,omitempty"`
	// @optional
	ErrorCode int64 `json:"errorCode,omitempty"`
}

type DiskUsageInfo struct {
	FinalDiskUsage  int64  `json:"finalDiskUsage"`
	NeededFreeSpace int64  `json:"neededFreeSpace"`
	Accuracy        string `json:"accuracy"`
}

// @name Caves.GetSettings
// @category Install
// @caller client
type CavesGetSettingsParams struct {
	// ID of the cave to retrieve settings for.
	CaveID string `json:"caveId"`
}

func (p CavesGetSettingsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type CavesGetSettingsResult struct {
	Settings CaveSettings `json:"settings"`
}

// @name Caves.SetSettings
// @category Install
// @caller client
type CavesSetSettingsParams struct {
	// ID of the cave to store settings for.
	CaveID string `json:"caveId"`

	// Full settings object replacement.
	Settings *CaveSettings `json:"settings"`
}

func (p CavesSetSettingsParams) Validate() error {
	err := validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
		validation.Field(&p.Settings, validation.Required),
	)
	if err != nil {
		return err
	}

	return validateCaveSettings(p.Settings)
}

type CavesSetSettingsResult struct{}

// @name Caves.SetPinned
// @category Install
// @caller client
type CavesSetPinnedParams struct {
	// ID of the cave to pin/unpin
	CaveID string `json:"caveId"`

	// Pinned state the cave should have after this call
	Pinned bool `json:"pinned"`
}

func (p CavesSetPinnedParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type CavesSetPinnedResult struct{}

// Create a shortcut for an existing cave .
//
// @name Install.CreateShortcut
// @category Install
// @caller client
type InstallCreateShortcutParams struct {
	CaveID string `json:"caveId"`
}

func (p InstallCreateShortcutParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type InstallCreateShortcutResult struct {
}

// Perform an install that was previously queued via
// @@InstallQueueParams.
//
// Can be cancelled by passing the same `ID` to @@InstallCancelParams.
//
// @name Install.Perform
// @category Install
// @tags Cancellable
// @caller client
type InstallPerformParams struct {
	// ID that can be later used in @@InstallCancelParams
	ID string `json:"id"`

	// The folder turned by @@InstallQueueParams
	StagingFolder string `json:"stagingFolder"`
}

func (p InstallPerformParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
		validation.Field(&p.StagingFolder, validation.Required),
	)
}

type InstallPerformResult struct {
	CaveID string              `json:"caveId"`
	Events []hush.InstallEvent `json:"events"`
}

// Attempt to gracefully cancel an ongoing operation.
//
// @name Install.Cancel
// @category Install
// @caller client
type InstallCancelParams struct {
	// The UUID of the task to cancel, as passed to @@OperationStartParams
	ID string `json:"id"`
}

func (p InstallCancelParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type InstallCancelResult struct {
	DidCancel bool `json:"didCancel"`
}

// UninstallParams contains all the parameters needed to perform
// an uninstallation for a game via @@OperationStartParams.
//
// @name Uninstall.Perform
// @category Install
// @caller client
type UninstallPerformParams struct {
	// The cave to uninstall
	CaveID string `json:"caveId"`

	// If true, don't attempt to run any uninstallers, just
	// remove the DB record and burn the install folder to the ground.
	// @optional
	Hard bool `json:"hard"`
}

func (p UninstallPerformParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type UninstallPerformResult struct{}

// Prepare to queue a version switch. The client will
// receive an @@InstallVersionSwitchPickParams.
//
// @name Install.VersionSwitch.Queue
// @category Install
// @caller client
type InstallVersionSwitchQueueParams struct {
	// The cave to switch to a different version
	CaveID string `json:"caveId"`
}

func (p InstallVersionSwitchQueueParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type InstallVersionSwitchQueueResult struct {
}

// Let the user pick which version to switch to.
//
// @category Install
// @caller server
type InstallVersionSwitchPickParams struct {
	Cave   *Cave           `json:"cave"`
	Upload *itchio.Upload  `json:"upload"`
	Builds []*itchio.Build `json:"builds"`
}

func (p InstallVersionSwitchPickParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Cave, validation.Required),
		validation.Field(&p.Upload, validation.Required),
	)
}

type InstallVersionSwitchPickResult struct {
	// A negative index aborts the version switch
	Index int64 `json:"index"`
}

// GameCredentials contains all the credentials required to make API requests
// including the download key if any.
type GameCredentials struct {
	// A valid itch.io API key
	APIKey string `json:"apiKey"`
	// A download key identifier, or 0 if no download key is available
	// @optional
	DownloadKey int64 `json:"downloadKey"`
}

func (gc *GameCredentials) JustAPIKey() *GameCredentials {
	return &GameCredentials{
		APIKey: gc.APIKey,
	}
}

// Asks the user to pick between multiple available uploads
//
// @category Install
// @tags Dialog
// @caller server
type PickUploadParams struct {
	// An array of upload objects to choose from
	Uploads []*itchio.Upload `json:"uploads"`
}

func (p PickUploadParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Uploads, validation.Required),
	)
}

type PickUploadResult struct {
	// The index (in the original array) of the upload that was picked,
	// or a negative value to cancel.
	Index int64 `json:"index"`
}

// Sent periodically during @@InstallPerformParams to inform on the current state of an install
//
// @name Progress
// @category Install
type ProgressNotification struct {
	// An overall progress value between 0 and 1
	Progress float64 `json:"progress"`
	// Estimated completion time for the operation, in seconds (floating)
	ETA float64 `json:"eta"`
	// Network bandwidth used, in bytes per second (floating)
	BPS float64 `json:"bps"`
}

// @category Install
type TaskReason string

const (
	// Task was started for an install operation
	TaskReasonInstall TaskReason = "install"
	// Task was started for an uninstall operation
	TaskReasonUninstall TaskReason = "uninstall"
)

// @category Install
type TaskType string

const (
	// We're fetching files from a remote server
	TaskTypeDownload TaskType = "download"
	// We're running an installer
	TaskTypeInstall TaskType = "install"
	// We're running an uninstaller
	TaskTypeUninstall TaskType = "uninstall"
	// We're applying some patches
	TaskTypeUpdate TaskType = "update"
	// We're healing from a signature and heal source
	TaskTypeHeal TaskType = "heal"
)

// Each operation is made up of one or more tasks. This notification
// is sent during @@OperationStartParams whenever a specific task starts.
//
// @category Install
type TaskStartedNotification struct {
	// Why this task was started
	Reason TaskReason `json:"reason"`
	// Is this task a download? An install?
	Type TaskType `json:"type"`
	// The game this task is dealing with, absent for uninstall tasks
	// @optional
	Game *itchio.Game `json:"game,omitempty"`
	// The upload this task is dealing with, absent for uninstall tasks
	// @optional
	Upload *itchio.Upload `json:"upload,omitempty"`
	// The build this task is dealing with (if any)
	// @optional
	Build *itchio.Build `json:"build,omitempty"`
	// Total size in bytes
	// @optional
	TotalSize int64 `json:"totalSize,omitempty"`
}

// Sent during @@OperationStartParams whenever a task succeeds for an operation.
//
// @category Install
type TaskSucceededNotification struct {
	Type TaskType `json:"type"`
	// If the task installed something, then this contains
	// info about the game, upload, build that were installed
	// @optional
	InstallResult *InstallResult `json:"installResult,omitempty"`
}

// What was installed by a subtask of @@OperationStartParams.
//
// See @@TaskSucceededNotification.
//
// @category Install
// @kind type
type InstallResult struct {
	// The game we installed
	Game *itchio.Game `json:"game"`
	// The upload we installed
	Upload *itchio.Upload `json:"upload"`
	// The build we installed
	// @optional
	Build *itchio.Build `json:"build,omitempty"`
	// TODO: verdict ?
}

// @name Install.Locations.List
// @category Install
// @caller client
type InstallLocationsListParams struct {
}

func (p InstallLocationsListParams) Validate() error {
	return nil
}

type InstallLocationsListResult struct {
	InstallLocations []*InstallLocationSummary `json:"installLocations"`
}

// @name Install.Locations.Add
// @category Install
// @caller client
type InstallLocationsAddParams struct {
	// identifier of the new install location.
	// if not specified, will be generated.
	// @optional
	ID string `json:"id"`

	// path of the new install location
	Path string `json:"path"`
}

func (p InstallLocationsAddParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Path, validation.Required),
	)
}

type InstallLocationsAddResult struct {
	// Null when the install location already existed at the same path
	// @optional
	InstallLocation *InstallLocationSummary `json:"installLocation,omitempty"`
}

// @name Install.Locations.Remove
// @category Install
// @caller client
type InstallLocationsRemoveParams struct {
	// identifier of the install location to remove
	ID string `json:"id"`
}

func (p InstallLocationsRemoveParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type InstallLocationsRemoveResult struct {
}

// @name Install.Locations.GetByID
// @category Install
// @caller client
type InstallLocationsGetByIDParams struct {
	// identifier of the install location to remove
	ID string `json:"id"`
}

func (p InstallLocationsGetByIDParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type InstallLocationsGetByIDResult struct {
	InstallLocation *InstallLocationSummary `json:"installLocation"`
}

// @name Install.Locations.Scan
// @category Install
// @caller client
type InstallLocationsScanParams struct {
	// path to a legacy marketDB
	// @optional
	LegacyMarketPath string `json:"legacyMarketPath"`
}

func (p InstallLocationsScanParams) Validate() error {
	return nil
}

// Sent during @@InstallLocationsScanParams whenever
// a game is found.
//
// @name Install.Locations.Scan.Yield
// @category Install
type InstallLocationsScanYieldNotification struct {
	Game *itchio.Game `json:"game"`
}

// Sent at the end of @@InstallLocationsScanParams
//
// @name Install.Locations.Scan.ConfirmImport
// @category Install
// @caller server
type InstallLocationsScanConfirmImportParams struct {
	// number of items that will be imported
	NumItems int64 `json:"numItems"`
}

func (p InstallLocationsScanConfirmImportParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.NumItems, validation.Required),
	)
}

type InstallLocationsScanConfirmImportResult struct {
	Confirm bool `json:"confirm"`
}

type InstallLocationsScanResult struct {
	NumFoundItems    int64 `json:"numFoundItems"`
	NumImportedItems int64 `json:"numImportedItems"`
}

//----------------------------------------------------------------------
// Downloads
//----------------------------------------------------------------------

// Queue a download that will be performed later by
// @@DownloadsDriveParams.
//
// @name Downloads.Queue
// @category Downloads
// @caller client
type DownloadsQueueParams struct {
	Item *InstallQueueResult `json:"item"`
}

func (p DownloadsQueueParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Item, validation.Required),
	)
}

type DownloadsQueueResult struct {
}

// Put a download on top of the queue.
//
// @name Downloads.Prioritize
// @category Downloads
// @caller client
type DownloadsPrioritizeParams struct {
	DownloadID string `json:"downloadId"`
}

func (p DownloadsPrioritizeParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.DownloadID, validation.Required),
	)
}

type DownloadsPrioritizeResult struct {
}

// List all known downloads.
//
// @name Downloads.List
// @category Downloads
// @caller client
type DownloadsListParams struct {
}

func (p DownloadsListParams) Validate() error {
	return nil
}

type DownloadsListResult struct {
	Downloads []*Download `json:"downloads"`
}

// Removes all finished downloads from the queue.
//
// @name Downloads.ClearFinished
// @category Downloads
// @caller client
type DownloadsClearFinishedParams struct {
}

func (p DownloadsClearFinishedParams) Validate() error {
	return nil
}

type DownloadsClearFinishedResult struct {
}

// Drive downloads, which is: perform them one at a time,
// until they're all finished.
//
// @name Downloads.Drive
// @category Downloads
// @caller client
type DownloadsDriveParams struct{}

func (p DownloadsDriveParams) Validate() error {
	return nil
}

type DownloadsDriveResult struct{}

// Stop driving downloads gracefully.
//
// @name Downloads.Drive.Cancel
// @category Downloads
// @caller client
type DownloadsDriveCancelParams struct{}

func (p DownloadsDriveCancelParams) Validate() error {
	return nil
}

type DownloadsDriveCancelResult struct {
	DidCancel bool `json:"didCancel"`
}

// @name Downloads.Drive.Progress
type DownloadsDriveProgressNotification struct {
	Download *Download         `json:"download"`
	Progress *DownloadProgress `json:"progress"`
	// BPS values for the last minute
	SpeedHistory []float64 `json:"speedHistory"`
}

// @name Downloads.Drive.Started
type DownloadsDriveStartedNotification struct {
	Download *Download `json:"download"`
}

// @name Downloads.Drive.Errored
type DownloadsDriveErroredNotification struct {
	// The download that errored. It contains all the error
	// information: a short message, a full stack trace,
	// and a butlerd error code.
	Download *Download `json:"download"`
}

// @name Downloads.Drive.Finished
type DownloadsDriveFinishedNotification struct {
	Download *Download `json:"download"`
	// Events recorded during the operation (install, upgrade, heal...).
	// Not persisted with the download, so this notification is the only
	// place to get them.
	// @optional
	Events []hush.InstallEvent `json:"events,omitempty"`
}

// @name Downloads.Drive.Discarded
type DownloadsDriveDiscardedNotification struct {
	Download *Download `json:"download"`
}

// Sent during @@DownloadsDriveParams to inform on network
// status changes.
//
// @name Downloads.Drive.NetworkStatus
type DownloadsDriveNetworkStatusNotification struct {
	// The current network status
	Status NetworkStatus `json:"status"`
}

type NetworkStatus string

const (
	NetworkStatusOnline  NetworkStatus = "online"
	NetworkStatusOffline NetworkStatus = "offline"
)

type DownloadReason string

const (
	DownloadReasonInstall       DownloadReason = "install"
	DownloadReasonReinstall     DownloadReason = "reinstall"
	DownloadReasonUpdate        DownloadReason = "update"
	DownloadReasonVersionSwitch DownloadReason = "version-switch"
)

// Represents a download queued, which will be
// performed whenever @@DownloadsDriveParams is called.
type Download struct {
	ID string `json:"id"`
	// Only set if the download errored
	// @optional
	Error *string `json:"error,omitempty"`
	// Only set if the download errored
	// @optional
	ErrorMessage *string `json:"errorMessage,omitempty"`
	// Only set if the download errored
	// @optional
	ErrorCode *int64         `json:"errorCode,omitempty"`
	Reason    DownloadReason `json:"reason"`
	Position  int64          `json:"position"`
	CaveID    string         `json:"caveId"`
	Game      *itchio.Game   `json:"game"`
	Upload    *itchio.Upload `json:"upload"`
	// Null for non-wharf uploads
	// @optional
	Build     *itchio.Build `json:"build,omitempty"`
	StartedAt *time.Time    `json:"startedAt"`
	// Null until the download finishes or errors
	// @optional
	FinishedAt    *time.Time `json:"finishedAt,omitempty"`
	StagingFolder string     `json:"stagingFolder"`
}

type DownloadProgress struct {
	Stage    string  `json:"stage"`
	Progress float64 `json:"progress"`
	ETA      float64 `json:"eta"`
	BPS      float64 `json:"bps"`
}

// Retries a download that has errored
//
// @name Downloads.Retry
// @category Downloads
// @caller client
type DownloadsRetryParams struct {
	DownloadID string `json:"downloadId"`
}

func (p DownloadsRetryParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.DownloadID, validation.Required),
	)
}

type DownloadsRetryResult struct{}

// Attempts to discard a download
//
// @name Downloads.Discard
// @category Downloads
// @caller client
type DownloadsDiscardParams struct {
	DownloadID string `json:"downloadId"`
}

func (p DownloadsDiscardParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.DownloadID, validation.Required),
	)
}

type DownloadsDiscardResult struct{}

//----------------------------------------------------------------------
// CheckUpdate
//----------------------------------------------------------------------

// Looks for game updates.
//
// If a list of cave identifiers is passed, will only look for
// updates for these caves *and will ignore snooze*.
//
// Otherwise, will look for updates for all games, respecting snooze.
//
// Updates found are regularly sent via @@GameUpdateAvailableNotification, and
// then all at once in the result.
//
// @category Update
// @caller client
type CheckUpdateParams struct {
	// If specified, will only look for updates to these caves
	// @optional
	CaveIDs []string `json:"caveIds"`

	// If specified, will log information even when we have no warnings/errors
	// @optional
	Verbose bool `json:"verbose"`
}

func (p CheckUpdateParams) Validate() error {
	return nil
}

type CheckUpdateResult struct {
	// Any updates found (might be empty)
	Updates []*GameUpdate `json:"updates"`
	// Warnings messages logged while looking for updates
	Warnings []string `json:"warnings"`
}

// Sent during @@CheckUpdateParams, every time butler
// finds an update for a game. Can be safely ignored if displaying
// updates as they are found is not a requirement for the client.
//
// @category Update
// @tags Optional
type GameUpdateAvailableNotification struct {
	Update *GameUpdate `json:"update"`
}

// Describes an available update for a particular game install.
//
// @category Update
type GameUpdate struct {
	// Cave we found an update for
	CaveID string `json:"caveId"`

	// Game we found an update for
	Game *itchio.Game `json:"game"`

	// True if this is a direct update, ie. we're on
	// a channel that still exists, and there's a new build
	// False if it's an indirect update, for example a new
	// upload that appeared after we installed, but we're
	// not sure if it's an upgrade or other additional content
	Direct bool `json:"direct"`

	// Available choice of updates
	Choices []*GameUpdateChoice `json:"choices"`
}

// One possible upload/build choice to upgrade a cave
//
// @category update
type GameUpdateChoice struct {
	// Upload to be installed
	Upload *itchio.Upload `json:"upload"`
	// Build to be installed, null for non-wharf uploads
	// @optional
	Build *itchio.Build `json:"build,omitempty"`
	// How confident we are that this is the right upgrade
	Confidence float64 `json:"confidence"`
}

// Snoozing a cave means we ignore all new uploads (that would
// be potential updates) between the cave's last install operation
// and now.
//
// This can be undone by calling @@CheckUpdateParams with this specific
// cave identifier.
//
// @category Update
// @caller client
type SnoozeCaveParams struct {
	CaveID string `json:"caveId"`
}

func (p SnoozeCaveParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type SnoozeCaveResult struct {
}

//----------------------------------------------------------------------
// Launch
//----------------------------------------------------------------------

// Scan a cave's install folder for executables, scripts and game payloads
// across all platforms. The result lists all detected candidates and
// pairs each manifest action with its matching files and folders.
//
// @name Launch.Inspect
// @category Launch
// @caller client
type LaunchInspectParams struct {
	CaveID string `json:"caveId"`

	// Inspect native executables for dependencies such as imported libraries,
	// required glibc versions and SDL versions. This adds work per executable.
	// @optional
	DeepProbe bool `json:"deepProbe,omitempty"`
}

func (p LaunchInspectParams) Validate() error {
	return validation.ValidateStruct(&p, validation.Field(&p.CaveID, validation.Required))
}

type LaunchInspectResult struct {
	InstallFolder string `json:"installFolder"`
	// Includes helper programs. Multiple flavors can share a path.
	Candidates []*dash.Candidate `json:"candidates"`
	// Manifest order, including actions with no local matches.
	Actions []InspectedAction `json:"actions"`
}

type InspectedAction struct {
	Action  manifest.Action `json:"action"`
	Matches []ActionMatch   `json:"matches"`
}

type ActionMatch struct {
	// Slash-separated launch path relative to the installation root.
	// For symlinks this may differ from the scanned candidate path.
	RelativePath string `json:"relativePath"`
	// Metadata for the matched file or folder when its format is recognized.
	// @optional
	Candidate *dash.Candidate `json:"candidate,omitempty"`
}

// List the launch targets found for a cave, without launching anything.
// This is the same list @@LaunchParams considers when picking (or asking
// the client to pick) what to launch.
//
// May refresh the upload's metadata from the itch.io API (and save it to
// the local database); works offline with a warning. Unlike @@LaunchParams,
// this does not wait for the install folder lock, so it returns while a
// game is running; results obtained during an install operation may be
// transient.
//
// @name Launch.GetTargets
// @category Launch
// @caller client
type LaunchGetTargetsParams struct {
	// The ID of the cave to list launch targets for
	CaveID string `json:"caveId"`

	// Payload flavors the client can run with a runtime of its own, in
	// dash's vocabulary: "love", "godot-pck", "rom:nes", "rom:gba", or
	// "rom" for every console. Matching payloads are returned with the
	// @@LaunchStrategyRuntime strategy, for the client to launch itself;
	// butler never runs them. When empty, payloads are only listed when
	// nothing else is launchable, as before.
	// @optional
	Runtimes []string `json:"runtimes,omitempty"`

	// Fill the dependency record of native candidates: imports, glibc
	// version, SDL version and how it is linked, display libraries
	// (see LinuxInfo and WindowsInfo). Parses section tables of every
	// native executable in the install folder, so it costs more than
	// the default sniff; leave it off unless the client acts on it.
	// @optional
	DeepProbe bool `json:"deepProbe,omitempty"`

	// The client runs an AppImage from a tree unpacked next to it
	// (X.AppImage.d/AppRun) rather than mounting the image. An image
	// whose tree has an AppRun is left out of the targets so the AppRun
	// is listed in its place.
	// @optional
	UnpackedAppImages bool `json:"unpackedAppImages,omitempty"`
}

func (p LaunchGetTargetsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
}

type LaunchGetTargetsResult struct {
	// All launch targets found for the cave. Manifest actions are listed
	// in manifest order.
	Targets []*LaunchTarget `json:"targets"`
}

// Attempt to launch an installed game.
//
// @name Launch
// @category Launch
// @caller client
type LaunchParams struct {
	// The ID of the cave to launch
	CaveID string `json:"caveId"`

	// The directory to use to store installer files for prerequisites.
	// When empty, launching a title that turns out to require
	// prerequisites fails (via the PrereqsFailed flow); most titles
	// require none.
	// @optional
	PrereqsDir string `json:"prereqsDir,omitempty"`

	// Force installing all prerequisites, even if they're already marked as installed
	// @optional
	ForcePrereqs bool `json:"forcePrereqs,omitempty"`

	// Sandbox preference for this launch. When omitted, the cave's sandbox
	// setting applies, then the manifest opt-in. An explicit value overrides
	// both.
	// @optional
	Sandbox *bool `json:"sandbox,omitempty"`

	// Sandbox configuration options. Only applied when sandbox is enabled.
	// When omitted, the cave's persisted sandbox overrides merge per knob
	// over the client defaults; an explicit value replaces both as a whole.
	// @optional
	SandboxOptions *SandboxOptions `json:"sandboxOptions,omitempty"`

	// Command template applied to native launches. Use %command% as a standalone
	// token to place the resolved game command. Without it, tokens are appended
	// as arguments to the resolved command. When omitted, the cave's
	// commandTemplate setting applies.
	// @optional
	CommandTemplate string `json:"commandTemplate,omitempty"`

	// Launch target to use, skipping the target picker. Matched against
	// manifest action names first, then against target paths (relative to
	// the install folder); the first match wins.
	// Takes precedence over the launchTarget cave setting. If it matches
	// no target, the launch fails with CodeLaunchTargetNotFound.
	// @optional
	Target string `json:"target,omitempty"`

	// Name of the runner to launch through, one of those the launch
	// target lists (see @@LaunchRunner). Takes precedence over the runner
	// cave setting. If the target doesn't list it, the launch fails with
	// CodeLaunchRunnerNotAvailable. A sandboxed launch through a runner
	// the sandbox can't be used with fails with CodeLaunchRunnerNoSandbox,
	// whichever way the runner was chosen.
	// @optional
	Runner string `json:"runner,omitempty"`

	// Profile whose account receives gameplay-session updates. When zero,
	// Butler resolves any suitable profile (legacy behavior).
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`

	// When non-empty, declares the launch strategies this client can
	// serve. Targets using other strategies are excluded from selection;
	// if none remain, or an explicit target or the cave's saved launch
	// target names an excluded one, the launch fails with
	// CodeLaunchStrategyNotAllowed before any launcher or session side
	// effects. Checked under the install folder lock, so it is
	// not subject to the Launch.GetTargets race. Target discovery may still
	// refresh metadata over the network before this check.
	// @optional
	AllowedStrategies []LaunchStrategy `json:"allowedStrategies,omitempty"`

	// Payload flavors the client runs with a runtime of its own, as for
	// @@LaunchGetTargetsParams. Matching payloads become targets with the
	// @@LaunchStrategyRuntime strategy, which are launched by asking the
	// client (@@RuntimeLaunchParams). Pass the same list that produced the
	// target being launched, or the target will not be found.
	// @optional
	Runtimes []string `json:"runtimes,omitempty"`

	// Pass the same value that produced the target being launched, see
	// @@LaunchGetTargetsParams.
	// @optional
	UnpackedAppImages bool `json:"unpackedAppImages,omitempty"`

	// Client-supplied defaults for knobs that both the explicit params and
	// the cave's settings leave unset, typically sourced from a frontend's
	// global preferences. Resolution order: explicit params, then cave
	// settings, then these defaults, then the manifest (for the sandbox
	// opt-in). Sandbox options resolve per knob between settings and
	// defaults, but an explicit sandboxOptions param replaces both as a
	// whole.
	// @optional
	Defaults *LaunchDefaults `json:"defaults,omitempty"`
}

// Client-supplied launch defaults, applied below per-cave settings.
// See @@LaunchParams.
type LaunchDefaults struct {
	// Sandbox default. Absent (not false) when the frontend has no global
	// sandbox preference, so a manifest opt-in still applies.
	// @optional
	Sandbox *bool `json:"sandbox,omitempty"`

	// Default sandbox runner type.
	// @optional
	SandboxType *SandboxType `json:"sandboxType,omitempty"`

	// Default for cutting network access inside the sandbox.
	// @optional
	SandboxNoNetwork *bool `json:"sandboxNoNetwork,omitempty"`

	// Default extra environment variables allowed through the sandbox.
	// @optional
	SandboxAllowEnv []string `json:"sandboxAllowEnv,omitempty"`
}

type SandboxType string

const (
	SandboxTypeAuto       SandboxType = "auto"
	SandboxTypeBubblewrap SandboxType = "bubblewrap"
	SandboxTypeFirejail   SandboxType = "firejail"
	SandboxTypeFuji       SandboxType = "fuji"
)

var SandboxTypeList = []interface{}{
	SandboxTypeAuto,
	SandboxTypeBubblewrap,
	SandboxTypeFirejail,
	SandboxTypeFuji,
}

// Options for controlling sandbox behavior.
type SandboxOptions struct {
	// Which sandbox runner to use. Empty string means auto-detect.
	// @optional
	Type SandboxType `json:"type,omitempty"`

	// (Linux Only) If true, disable network access within the sandbox.
	// @optional
	NoNetwork bool `json:"noNetwork,omitempty"`

	// (Linux Only) List of environment variable names to allow through from the host into the sandbox.
	// @optional
	AllowEnv []string `json:"allowEnv,omitempty"`
}

func validateCaveSettings(settings *CaveSettings) error {
	if settings == nil {
		return nil
	}

	if settings.SandboxType != nil && *settings.SandboxType != "" {
		err := validation.Validate(*settings.SandboxType, validation.In(SandboxTypeList...))
		if err != nil {
			return fmt.Errorf("settings.sandboxType: %w", err)
		}
	}

	if err := ValidateCommandTemplate(settings.CommandTemplate); err != nil {
		return fmt.Errorf("settings.commandTemplate: %w", err)
	}

	return nil
}

func (p LaunchParams) Validate() error {
	err := validation.ValidateStruct(&p,
		validation.Field(&p.CaveID, validation.Required),
	)
	if err != nil {
		return err
	}
	if p.SandboxOptions != nil && p.SandboxOptions.Type != "" {
		err = validation.Validate(p.SandboxOptions.Type, validation.In(SandboxTypeList...))
		if err != nil {
			return fmt.Errorf("sandboxOptions.type: %w", err)
		}
	}
	if err := ValidateCommandTemplate(p.CommandTemplate); err != nil {
		return fmt.Errorf("commandTemplate: %w", err)
	}
	return nil
}

type LaunchResult struct {
}

// Prepare an installed game for the client to run. Butler holds the
// installation lock, checks license acceptance and tracks playtime.
// Keep the connection open and answer @@ExternalLaunchParams followed
// by @@ExternalLaunchWaitParams when the game starts.
//
// @name Launch.External
// @category Launch
// @caller client
type LaunchExternalParams struct {
	CaveID string `json:"caveId"`
	// Profile to credit for the session. Defaults to a profile with access.
	// @optional
	ProfileID int64 `json:"profileId,omitempty"`
	// Select an entry from @@LaunchInspectParams. Omit when the client
	// supplies its own executable and only needs the base environment.
	// @optional
	Target *LaunchExternalSelector `json:"target,omitempty"`
}

func (p LaunchExternalParams) Validate() error {
	if p.CaveID == "" {
		return &RpcError{Code: jsonrpc2.CodeInvalidParams, Message: "caveId is required"}
	}
	if p.Target == nil {
		return nil
	}
	if p.Target.RelativePath == "" {
		return &RpcError{Code: jsonrpc2.CodeInvalidParams, Message: "target.relativePath is required"}
	}
	if (p.Target.ActionName == "") != (p.Target.ActionPath == "") {
		return &RpcError{Code: jsonrpc2.CodeInvalidParams, Message: "supply target.actionName and target.actionPath together"}
	}
	return nil
}

type LaunchExternalResult struct{}

type LaunchExternalSelector struct {
	// RelativePath of an action match, or Path of a scanned candidate.
	RelativePath string `json:"relativePath"`
	// Select one format when a file contains multiple candidates.
	// @optional
	Flavor dash.Flavor `json:"flavor,omitempty"`
	// Supply both the original action name and path to use its arguments and scope.
	// @optional
	ActionName string `json:"actionName,omitempty"`
	// Original manifest path, including any {{EXT}} template.
	// @optional
	ActionPath string `json:"actionPath,omitempty"`
}

type ExternalLaunchTarget struct {
	RelativePath   string `json:"relativePath"`
	FullTargetPath string `json:"fullTargetPath"`
	// @optional
	Candidate *dash.Candidate `json:"candidate,omitempty"`
	// @optional
	Action *manifest.Action `json:"action,omitempty"`
}

// Start the game and reply as soon as the process has started. Keep its
// exit status for @@ExternalLaunchWaitParams, even if it exits immediately.
// The client is responsible for process cleanup if the connection closes.
//
// @category Launch
// @caller server
type ExternalLaunchParams struct {
	InstallFolder string `json:"installFolder"`
	// @optional
	Target *ExternalLaunchTarget `json:"target,omitempty"`
	// @optional
	WorkingDirectory string `json:"workingDirectory,omitempty"`
	// Arguments from the selected action.
	Args []string `json:"args"`
	// Environment for the game. May contain scoped credentials.
	Env map[string]string `json:"env"`
}

func (p ExternalLaunchParams) Validate() error {
	return validation.ValidateStruct(&p, validation.Field(&p.InstallFolder, validation.Required))
}

type ExternalLaunchResult struct {
	// Return false for cancellation or a failed spawn. True starts the play session.
	Started *bool `json:"started"`
}

// Wait for the game to exit and reply with its outcome. Butler records
// playtime from the start acknowledgement through this reply.
//
// @name ExternalLaunch.Wait
// @category Launch
// @caller server
type ExternalLaunchWaitParams struct{}

func (p ExternalLaunchWaitParams) Validate() error { return nil }

type ExternalLaunchWaitResult struct {
	// A deliberate quit counts as a normal exit.
	Crashed *bool `json:"crashed"`
}

// Sent during @@LaunchParams, when the game is configured, prerequisites are installed
// sandbox is set up (if enabled), and the game is actually running.
//
// @category Launch
type LaunchRunningNotification struct {
	// The process butler started, when it runs the game itself: the
	// game's, or the wrapper's around it (a sandbox, or `open` for a
	// macOS bundle). Absent for a launch butler does not run (html, url,
	// shell, runtime). A client that must name the game to something
	// outside butler, such as a firmware's kill hotkey, names this.
	//
	// @optional
	Pid int64 `json:"pid,omitempty"`
}

// Sent during @@LaunchParams, when the game has actually exited.
//
// @category Launch
type LaunchExitedNotification struct{}

// Sent during @@LaunchParams if the game/application comes with a service license
// agreement.
//
// @tags Dialogs
// @category Launch
// @caller server
type AcceptLicenseParams struct {
	// The full text of the license agreement, in its default
	// language, which is usually English.
	Text string `json:"text"`
}

func (p AcceptLicenseParams) Validate() error {
	return nil
}

type AcceptLicenseResult struct {
	// true if the user accepts the terms of the license, false otherwise.
	// Note that false will cancel the launch.
	Accept bool `json:"accept"`
}

// Sent during @@LaunchParams, ask the user to pick a manifest action to launch.
//
// See [itch app manifests](https://itch.io/docs/itch/integrating/manifest.html).
//
// @tags Dialogs
// @category Launch
// @caller server
type PickManifestActionParams struct {
	// A list of actions to pick from. Must be shown to the user in the order they're passed.
	Actions []*manifest.Action `json:"actions"`
}

func (p PickManifestActionParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Actions, validation.Required),
	)
}

type PickManifestActionResult struct {
	// Index of action picked by user, or negative if aborting
	Index int `json:"index"`
}

// Ask the client to perform a shell launch, ie. open an item
// with the operating system's default handler (File explorer).
//
// Sent during @@LaunchParams.
//
// @category Launch
// @caller server
type ShellLaunchParams struct {
	// Absolute path of item to open, e.g. `D:\\Games\\Itch\\garden\\README.txt`
	ItemPath string `json:"itemPath"`
}

func (p ShellLaunchParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ItemPath, validation.Required),
	)
}

type ShellLaunchResult struct {
}

// Ask the client to perform an HTML launch, ie. open an HTML5
// game, ideally in an embedded browser.
//
// Sent during @@LaunchParams.
//
// @category Launch
// @caller server
type HTMLLaunchParams struct {
	// Absolute path on disk to serve
	RootFolder string `json:"rootFolder"`
	// Path of index file, relative to root folder
	IndexPath string `json:"indexPath"`

	// Command-line arguments, to pass as `global.Itch.args`
	Args []string `json:"args"`
	// Environment variables, to pass as `global.Itch.env`
	Env map[string]string `json:"env"`
}

func (p HTMLLaunchParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.RootFolder, validation.Required),
		validation.Field(&p.IndexPath, validation.Required),
	)
}

type HTMLLaunchResult struct {
}

// Ask the client to run a payload with a runtime of its own: a ROM in
// its emulator, a LÖVE game in its LÖVE. This is how a client that
// manages the game process itself keeps butler's bookkeeping. Sent
// during @@LaunchParams for a @@LaunchStrategyRuntime target, after
// @@LaunchRunningNotification; the play session and the cave's play
// time run from then until the reply.
//
// Reply when the game has exited. A plain reply is a normal exit, an
// error reply is a failure or crash and fails the launch. butler never
// sees the process, so it cannot end it: when the launch is cancelled,
// the client ends the game itself.
//
// @category Launch
// @caller server
type RuntimeLaunchParams struct {
	// Absolute path of the payload: a file, or a folder for engines that
	// run one (a LÖVE game with its main.lua at the root).
	FullTargetPath string `json:"fullTargetPath"`
	// What the payload is, as dash found it: the flavor, and for ROMs
	// the system in Engine.Details.
	Candidate *dash.Candidate `json:"candidate"`

	// Command-line arguments from the manifest action, if any
	// @optional
	Args []string `json:"args,omitempty"`
	// Environment variables from the manifest action, if any
	// @optional
	Env map[string]string `json:"env,omitempty"`
}

func (p RuntimeLaunchParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.FullTargetPath, validation.Required),
		validation.Field(&p.Candidate, validation.Required),
	)
}

type RuntimeLaunchResult struct {
}

// Ask the client to perform an URL launch, ie. open an address
// with the system browser or appropriate.
//
// Sent during @@LaunchParams.
//
// @category Launch
// @caller server
type URLLaunchParams struct {
	// URL to open, e.g. `https://itch.io/community`
	URL string `json:"url"`
}

func (p URLLaunchParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.URL, validation.Required),
	)
}

type URLLaunchResult struct{}

// Ask the user to allow sandbox setup. Will be followed by
// a UAC prompt (on Windows) or a pkexec dialog (on Linux) if
// the user allows.
//
// Sent during @@LaunchParams.
//
// @category Launch
// @tags Dialogs
// @caller server
type AllowSandboxSetupParams struct{}

func (p AllowSandboxSetupParams) Validate() error {
	return nil
}

type AllowSandboxSetupResult struct {
	// Set to true if user allowed the sandbox setup, false otherwise
	Allow bool `json:"allow"`
}

// Sent during @@LaunchParams, when some prerequisites are about to be installed.
//
// This is a good time to start showing a UI element with the state of prereq
// tasks.
//
// Updates are regularly provided via @@PrereqsTaskStateNotification.
//
// @category Launch
type PrereqsStartedNotification struct {
	// A list of prereqs that need to be tended to
	Tasks map[string]*PrereqTask `json:"tasks"`
}

// Information about a prerequisite task.
//
// @category Launch
type PrereqTask struct {
	// Full name of the prerequisite, for example: `Microsoft .NET Framework 4.6.2`
	FullName string `json:"fullName"`
	// Order of task in the list. Respect this order in the UI if you want consistent progress indicators.
	Order int `json:"order"`
}

// Current status of a prerequisite task
//
// Sent during @@LaunchParams, after @@PrereqsStartedNotification, repeatedly
// until all prereq tasks are done.
//
// @category Launch
type PrereqsTaskStateNotification struct {
	// Short name of the prerequisite task (e.g. `xna-4.0`)
	Name string `json:"name"`
	// Current status of the prereq
	Status PrereqStatus `json:"status"`
	// Value between 0 and 1 (floating)
	Progress float64 `json:"progress"`
	// ETA in seconds (floating)
	ETA float64 `json:"eta"`
	// Network bandwidth used in bytes per second (floating)
	BPS float64 `json:"bps"`
}

// @category Launch
type PrereqStatus string

const (
	// Prerequisite has not started downloading yet
	PrereqStatusPending PrereqStatus = "pending"
	// Prerequisite is currently being downloaded
	PrereqStatusDownloading PrereqStatus = "downloading"
	// Prerequisite has been downloaded and is pending installation
	PrereqStatusReady PrereqStatus = "ready"
	// Prerequisite is currently installing
	PrereqStatusInstalling PrereqStatus = "installing"
	// Prerequisite was installed (successfully or not)
	PrereqStatusDone PrereqStatus = "done"
)

// Sent during @@LaunchParams, when all prereqs have finished installing (successfully or not)
//
// After this is received, it's safe to close any UI element showing prereq task state.
//
// @category Launch
type PrereqsEndedNotification struct {
}

// Sent during @@LaunchParams, when one or more prerequisites have failed to install.
// The user may choose to proceed with the launch anyway.
//
// @category Launch
// @caller server
type PrereqsFailedParams struct {
	// Short error
	Error string `json:"error"`
	// Longer error (to include in logs)
	ErrorStack string `json:"errorStack"`
}

func (p PrereqsFailedParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Error, validation.Required),
	)
}

type PrereqsFailedResult struct {
	// Set to true if the user wants to proceed with the launch in spite of the prerequisites failure
	Continue bool `json:"continue"`
}

//----------------------------------------------------------------------
// CleanDownloads
//----------------------------------------------------------------------

// Look for folders we can clean up in various download folders.
// This finds anything that doesn't correspond to any current downloads
// we know about.
//
// @name CleanDownloads.Search
// @category Clean Downloads
// @caller client
type CleanDownloadsSearchParams struct {
	// A list of folders to scan for potential subfolders to clean up
	Roots []string `json:"roots"`
	// A list of subfolders to not consider when cleaning
	// (staging folders for in-progress downloads)
	Whitelist []string `json:"whitelist"`
}

func (p CleanDownloadsSearchParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Roots, validation.Required),
	)
}

// @category Clean Downloads
type CleanDownloadsSearchResult struct {
	// Entries we found that could use some cleaning (with path and size information)
	Entries []*CleanDownloadsEntry `json:"entries"`
}

// @category Clean Downloads
type CleanDownloadsEntry struct {
	// The complete path of the file or folder we intend to remove
	Path string `json:"path"`
	// The size of the folder or file, in bytes
	Size int64 `json:"size"`
}

// Remove the specified entries from disk, freeing up disk space.
//
// @name CleanDownloads.Apply
// @category Clean Downloads
// @caller client
type CleanDownloadsApplyParams struct {
	Entries []*CleanDownloadsEntry `json:"entries"`
}

func (p CleanDownloadsApplyParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Entries, validation.Required),
	)
}

// @category Clean Downloads
type CleanDownloadsApplyResult struct{}

//----------------------------------------------------------------------
// System
//----------------------------------------------------------------------

// Get information on a filesystem.
//
// @name System.StatFS
// @category System
// @caller client
type SystemStatFSParams struct {
	Path string `json:"path"`
}

func (p SystemStatFSParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Path, validation.Required),
	)
}

type SystemStatFSResult struct {
	FreeSize  int64 `json:"freeSize"`
	TotalSize int64 `json:"totalSize"`
}

//----------------------------------------------------------------------
// Misc.
//----------------------------------------------------------------------

// Sent any time butler needs to send a log message. The client should
// relay them in their own stdout / stderr, and collect them so they
// can be part of an issue report if something goes wrong.
type LogNotification struct {
	// Level of the message (`info`, `warn`, etc.)
	Level LogLevel `json:"level"`
	// Contents of the message.
	//
	// Note: logs may contain non-ASCII characters, or even emojis.
	Message string `json:"message"`
}

type LogLevel string

const (
	// Hidden from logs by default, noisy
	LogLevelDebug LogLevel = "debug"
	// Just thinking out loud
	LogLevelInfo LogLevel = "info"
	// We're continuing, but we're not thrilled about it
	LogLevelWarning LogLevel = "warning"
	// We're eventually going to fail loudly
	LogLevelError LogLevel = "error"
)

// Test request: asks butler to double a number twice.
// First by calling @@TestDoubleParams, then by
// returning the result of that call doubled.
//
// Use that to try out your JSON-RPC 2.0 over TCP implementation.
//
// @name Test.DoubleTwice
// @category Test
// @caller client
type TestDoubleTwiceParams struct {
	// The number to quadruple
	Number int64 `json:"number"`
}

func (p TestDoubleTwiceParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Number, validation.Required),
	)
}

// @category Test
type TestDoubleTwiceResult struct {
	// The input, quadrupled
	Number int64 `json:"number"`
}

// Test request: return a number, doubled. Implement that to
// use @@TestDoubleTwiceParams in your testing.
//
// @name Test.Double
// @category Test
// @caller server
type TestDoubleParams struct {
	// The number to double
	Number int64 `json:"number"`
}

func (p TestDoubleParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Number, validation.Required),
	)
}

// Result for Test.Double
type TestDoubleResult struct {
	// The number, doubled
	Number int64 `json:"number"`
}

// butlerd JSON-RPC 2.0 error codes
type Code int64

// Note: codes -32000 to -32099 are reserved for the JSON-RPC
// protocol.

const (
	// An operation was cancelled gracefully
	CodeOperationCancelled Code = 499
	// An operation was aborted by the user
	CodeOperationAborted Code = 410

	// We tried to launch something, but the install folder just wasn't there
	CodeInstallFolderDisappeared Code = 404

	// We tried to install something, but could not find compatible uploads
	CodeNoCompatibleUploads Code = 2001

	// This title is hosted on an incompatible third-party website
	CodeUnsupportedHost Code = 3001

	// The download is an archive we can't extract: password protected,
	// compressed in a way that isn't supported, or with unsafe paths
	CodeInstallBadArchive Code = 3002

	// The disk ran out of space during an install
	CodeInstallDiskFull Code = 3003

	// A file or folder could not be written during an install because
	// access was denied
	CodeInstallAccessDenied Code = 3004

	// An antivirus blocked or removed a file during an install
	CodeInstallBlockedByAntivirus Code = 3005

	// The upload was deleted or replaced by its developer
	CodeInstallUploadGone Code = 3006

	// Nothing that can be launched was found
	CodeNoLaunchCandidates Code = 5000

	// The launch target explicitly requested via LaunchParams.target
	// did not match any launch target
	CodeLaunchTargetNotFound Code = 5001

	// The selected target's strategy is not in
	// LaunchParams.allowedStrategies
	CodeLaunchStrategyNotAllowed Code = 5002

	// The runner requested via LaunchParams.runner or the cave's runner
	// setting is not one the selected launch target can be run through
	CodeLaunchRunnerNotAvailable Code = 5003

	// The launch is sandboxed, and the sandbox can't be used with the
	// runner the launch goes through
	CodeLaunchRunnerNoSandbox Code = 5004

	// The operating system refused to start the executable: Smart App
	// Control, an antivirus, or missing permissions
	CodeLaunchBlocked Code = 5005

	// The executable has to be run as administrator
	CodeLaunchElevationRequired Code = 5006

	// The executable can't run on this machine: wrong architecture, or
	// not a program at all
	CodeLaunchBadExecutable Code = 5007

	// The launch ended with a non-zero exit code or a signal right after
	// it started. The process can be the game or what runs it
	CodeLaunchExitedWithError Code = 5008

	// Java Runtime Environment is required to launch this title.
	CodeJavaRuntimeNeeded Code = 6000

	// There is no Internet connection
	CodeNetworkDisconnected Code = 9000

	// API error
	CodeAPIError Code = 12000

	// The database is busy
	CodeDatabaseBusy Code = 16000

	// An install location could not be removed because it has active downloads
	CodeCantRemoveLocationBecauseOfActiveDownloads Code = 18000

	// The selected sandbox is not available on this system
	CodeSandboxNotAvailable Code = 19000

	// The profile explicitly requested for an operation does not exist
	CodeNoSuchProfile Code = 20000

	// No Steam login is stored, or Steam rejected the stored one.
	// Call @@PublishSteamSyncLoginParams.
	CodePublishSteamSyncNotLoggedIn Code = 21000
	// No Steam publisher key is stored. Call @@PublishSteamSyncSetPublisherKeyParams.
	CodePublishSteamSyncNoPublisherKey Code = 21001
	// The partner API rejected the publisher key.
	CodePublishSteamSyncPublisherKeyInvalid Code = 21002
	// The user declined the login on their phone, or the challenge expired.
	CodePublishSteamSyncLoginDenied Code = 21003
	// Another @@PublishSteamSyncLoginParams call is still waiting for approval.
	CodePublishSteamSyncLoginInProgress Code = 21004

	// The user pressed deny on the consent page.
	CodeProfileLoginWithDeviceDenied Code = 22000
	// Another @@ProfileLoginWithDeviceParams call is still waiting for approval.
	CodeProfileLoginWithDeviceInProgress Code = 22001
)

// Publish

// Pushes a new build to itch.io for a given target+channel. Heavy lifting
// (walk, diff, upload) runs in a `butler push` worker subprocess that butlerd
// spawns; butlerd brokers progress over PublishPushProgress notifications and
// kills the worker if the RPC's context is cancelled.
//
// For a no-side-effects "what would change?" preview, call Publish.PushPreview
// instead.
//
// @name Publish.Push
// @category Publish
// @caller client
type PublishPushParams struct {
	// itch.io profile to authenticate as
	ProfileID int64 `json:"profileId"`
	// Source path: directory or zip archive
	Src string `json:"src"`
	// Push target in user/slug or numeric form, e.g. "leafo/x-moon"
	Target string `json:"target"`
	// Channel name, e.g. "win-64"
	Channel string `json:"channel"`

	// Optional user-supplied version string for the build
	// @optional
	UserVersion string `json:"userVersion"`
	// Mark new channel as hidden on creation
	// @optional
	Hidden bool `json:"hidden"`
	// Skip push if the source matches the previous build
	// @optional
	IfChanged bool `json:"ifChanged"`
	// Dereference symlinks during walk
	// @optional
	Dereference bool `json:"dereference"`
	// When non-nil, overrides butler's default (--fix-permissions, default true)
	// @optional
	FixPermissions *bool `json:"fixPermissions,omitempty"`
	// When non-nil, overrides butler's default (--auto-wrap, default true)
	// @optional
	AutoWrap *bool `json:"autoWrap,omitempty"`
	// Tags the originating client for analytics (e.g. "app").
	// Defaults to "butlerd" if unset.
	// @optional
	Source string `json:"source"`
}

func (p PublishPushParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Src, validation.Required),
		validation.Field(&p.Target, validation.Required),
		validation.Field(&p.Channel, validation.Required),
	)
}

type PublishPushResult struct {
	// ID of the build that was created (0 if skipped)
	BuildID int64  `json:"buildId"`
	Channel string `json:"channel"`
	// True when no build was created because ifChanged found no diff
	Skipped bool `json:"skipped"`
}

// Reports what would change if Src were pushed to the given channel,
// without creating a build or uploading anything. Hashes the source; same
// cost as the diffing pass of a real push.
//
// @name Publish.PushPreview
// @category Publish
// @caller client
type PublishPushPreviewParams struct {
	// itch.io profile to authenticate as
	ProfileID int64 `json:"profileId"`
	// Source path: directory or zip archive
	Src string `json:"src"`
	// Push target in user/slug or numeric form, e.g. "leafo/x-moon"
	Target string `json:"target"`
	// Channel name, e.g. "win-64"
	Channel string `json:"channel"`

	// Dereference symlinks during walk
	// @optional
	Dereference bool `json:"dereference"`
	// When non-nil, overrides butler's default (--fix-permissions, default true)
	// @optional
	FixPermissions *bool `json:"fixPermissions,omitempty"`
	// When non-nil, overrides butler's default (--auto-wrap, default true)
	// @optional
	AutoWrap *bool `json:"autoWrap,omitempty"`
}

func (p PublishPushPreviewParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Src, validation.Required),
		validation.Field(&p.Target, validation.Required),
		validation.Field(&p.Channel, validation.Required),
	)
}

type PublishPushPreviewResult struct {
	Channel string `json:"channel"`
	// False when the channel has no previous build to compare against;
	// in that case every entry in the source is treated as new.
	HasParent bool `json:"hasParent"`
	// ID of the build the preview compared against. Absent when !HasParent.
	// @optional
	ParentBuildID int64 `json:"parentBuildId,omitempty"`
	// Total uncompressed size of the source container, in bytes. Header
	// context for the comparison summary.
	SourceSize int64 `json:"sourceSize"`
	// Per-entry change counts (files, dirs, symlinks combined).
	Comparison PublishPushComparison `json:"comparison"`
	// Per-category top changed files. Each list holds up to 20 entries
	// sorted by size descending (path ascending as tie-breaker). Dirs and
	// symlinks are excluded — they have no meaningful size. Unchanged
	// entries are never included. Each sub-slice is non-nil (empty when
	// the category has no changes); the renderer reconstructs the
	// cross-category "biggest changes overall" view by merging them.
	TopChangedFiles PublishPushTopChangedFiles `json:"topChangedFiles"`
}

// PublishPushTopChangedFiles groups the largest changed files in a push
// preview by status. See PublishPushPreviewResult.TopChangedFiles for the
// guarantees on each list.
type PublishPushTopChangedFiles struct {
	New      []PublishPushPreviewEntry `json:"new"`
	Modified []PublishPushPreviewEntry `json:"modified"`
	Deleted  []PublishPushPreviewEntry `json:"deleted"`
}

// PublishPushPreviewEntry is a single row in the "biggest changes" listing
// emitted with a push preview.
type PublishPushPreviewEntry struct {
	// Path within the source container.
	Path string `json:"path"`
	// One of "new", "modified", "deleted".
	Status string `json:"status"`
	// File size in bytes. For "deleted" this is the size on the previous
	// build (since the entry no longer exists in source); for "new" and
	// "modified" it's the size on the source side.
	Size int64 `json:"size"`
}

// PublishPushComparison summarises how the source compares to the channel's
// previous build. Counts cover files, dirs, and symlinks together; byte
// sums only reflect file sizes — dirs and symlinks contribute zero. New /
// Modified / Same byte sums are taken from the source side; Deleted bytes
// are taken from the previous build (those entries don't exist in source).
type PublishPushComparison struct {
	New      int `json:"new"`
	Modified int `json:"modified"`
	Deleted  int `json:"deleted"`
	Same     int `json:"same"`

	NewBytes      int64 `json:"newBytes"`
	ModifiedBytes int64 `json:"modifiedBytes"`
	DeletedBytes  int64 `json:"deletedBytes"`
	SameBytes     int64 `json:"sameBytes"`
}

// Emitted once, as soon as the worker has obtained a build ID from the
// itch.io API (i.e. after CreateBuild succeeds, before any data flows).
// Lets the caller associate its in-flight push with the server-side
// build before the upload completes.
//
// @name Publish.Push.BuildAssigned
// @category Publish
type PublishPushBuildAssignedNotification struct {
	BuildID int64  `json:"buildId"`
	Channel string `json:"channel"`
}

// Emitted if Publish.Push errors out after a build was assigned and the
// worker successfully marked the build as failed on the server. Lets the
// caller update its local view of the build to "failed" without having
// to poll. If the push fails before a build was assigned, no notification
// is emitted (only the RPC error is surfaced).
//
// @name Publish.Push.BuildFailed
// @category Publish
type PublishPushBuildFailedNotification struct {
	BuildID int64  `json:"buildId"`
	Channel string `json:"channel"`
	// Error message that was reported to the server.
	Message string `json:"message"`
}

// Periodic progress update emitted while a Publish.Push is in flight.
//
// @name Publish.Push.Progress
// @category Publish
type PublishPushProgressNotification struct {
	// 0..1; conservative estimate based on uploaded vs source size, since
	// patch size isn't known until the diff is fully written.
	Progress float64 `json:"progress"`
	// Estimated seconds remaining (0 if unknown). Refers to the upload, so
	// it's only meaningful once bytes are actually flowing to itch.io.
	ETA float64 `json:"eta"`
	// Upload bytes per second (0 if unknown). This is wire throughput, not
	// disk read speed.
	BPS float64 `json:"bps"`
	// Bytes read from the source container so far while computing the
	// patch. Compare to TotalBytes for diff-pass progress, which can
	// outpace UploadedBytes since reused/compressed-away bytes never hit
	// the wire.
	ReadBytes int64 `json:"readBytes"`
	// Total bytes in the source container.
	TotalBytes int64 `json:"totalBytes"`
	// Bytes of the patch uploaded to itch.io so far.
	UploadedBytes int64 `json:"uploadedBytes"`
	// Compressed patch size produced so far. Equals UploadedBytes once
	// upload catches up; the gap between them is the in-flight buffer.
	PatchBytes int64 `json:"patchBytes"`
}

// Lists all channels for a given push target via the wharf API.
//
// @name Publish.ListChannels
// @category Publish
// @caller client
type PublishListChannelsParams struct {
	ProfileID int64  `json:"profileId"`
	Target    string `json:"target"`
}

func (p PublishListChannelsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Target, validation.Required),
	)
}

type PublishListChannelsResult struct {
	// Channels keyed by name
	Channels map[string]*PublishChannel `json:"channels"`
}

// PublishChannel mirrors itchio.Channel — defined here so generous picks it
// up for the butlerd spec / TS bindings (the itchio.Channel definition lives
// in go-itchio/endpoints_wharf.go, which is not part of the assimilated set).
type PublishChannel struct {
	// Channel name, e.g. "win-64"
	Name string `json:"name"`
	// Platform tags for this channel
	Tags string `json:"tags"`
	// Latest upload tied to this channel
	// @optional
	Upload *itchio.Upload `json:"upload,omitempty"`
	// Most recent successfully-processed build, if any
	// @optional
	Head *itchio.Build `json:"head,omitempty"`
	// In-flight build that hasn't finished processing, if any
	// @optional
	Pending *itchio.Build `json:"pending,omitempty"`
}

// Returns information about a single channel.
//
// @name Publish.GetChannel
// @category Publish
// @caller client
type PublishGetChannelParams struct {
	ProfileID int64  `json:"profileId"`
	Target    string `json:"target"`
	Channel   string `json:"channel"`
}

func (p PublishGetChannelParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.Target, validation.Required),
		validation.Field(&p.Channel, validation.Required),
	)
}

type PublishGetChannelResult struct {
	// Null if the channel does not exist
	// @optional
	Channel *PublishChannel `json:"channel,omitempty"`
}

// Returns information about a single build by ID.
//
// @name Publish.GetBuild
// @category Publish
// @caller client
type PublishGetBuildParams struct {
	ProfileID int64 `json:"profileId"`
	BuildID   int64 `json:"buildId"`
}

func (p PublishGetBuildParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.BuildID, validation.Required),
	)
}

type PublishGetBuildResult struct {
	Build *itchio.Build `json:"build"`
}

// Lists builds across every game the current user develops or admins,
// powering the app's "Uploads" view. Results are fetched live from the
// itch.io API on every call (no local caching) so build state always
// reflects the server's current view.
//
// @name Publish.ListBuilds
// @category Publish
// @caller client
type PublishListBuildsParams struct {
	ProfileID int64 `json:"profileId"`

	// Page number, 1-based. Defaults to 1.
	// @optional
	Page int64 `json:"page"`

	// Page size. Server-capped at 100.
	// @optional
	PerPage int64 `json:"perPage"`

	// State filter. One of "live", "processing", "failed". Empty for all.
	// @optional
	State string `json:"state"`

	// If set, include aggregate totals in the response.
	// @optional
	IncludeTotals bool `json:"includeTotals"`

	// Build IDs in the "started" state to surface in the listing. Started
	// builds are normally hidden (most are abandoned pushes); naming them
	// here opts them in for the default and "processing" views, so the
	// dashboard can show its own in-flight pushes without leaking other
	// stale started builds. Server-capped at 100 IDs.
	// @optional
	StartedBuildIDs []int64 `json:"startedBuildIds"`
}

func (p PublishListBuildsParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.State, validation.In("live", "processing", "failed")),
	)
}

// Per-state counts plus editable project count, so the client can render
// filter-tab badges (All / Live / Processing / Failed) without re-querying.
type PublishBuildTotals struct {
	All          int64 `json:"all"`
	Live         int64 `json:"live"`
	Processing   int64 `json:"processing"`
	Failed       int64 `json:"failed"`
	ProjectCount int64 `json:"projectCount"`
}

type PublishListBuildsResult struct {
	// Builds for the requested page, ordered newest first. Each carries
	// nested game, upload, and user context.
	Builds []*itchio.Build `json:"builds"`

	Page    int64 `json:"page"`
	PerPage int64 `json:"perPage"`

	// Counts across the unfiltered set, for tab badges. Only populated when
	// requested with includeTotals.
	// @optional
	Totals *PublishBuildTotals `json:"totals,omitempty"`
}

// Dates

func FromDateTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

func ToDateTime(t time.Time) string {
	return t.Format(time.RFC3339)
}

// Cursors

type Cursor string

// Validation enums

var GameClassificationList = []interface{}{
	itchio.GameClassificationGame,
	itchio.GameClassificationTool,
	itchio.GameClassificationAssets,
	itchio.GameClassificationGameMod,
	itchio.GameClassificationPhysicalGame,
	itchio.GameClassificationSoundtrack,
	itchio.GameClassificationOther,
	itchio.GameClassificationComic,
	itchio.GameClassificationBook,
}

// Publish.SteamSync

// Steam credentials are global, not per profile: the publisher key
// belongs to a Steam partner account, not an itch.io user. They are kept
// in a file next to butler's own credentials, shared with the
// `butler steam-*` commands.

// Reports what Steam credentials are stored. Reads a local file only;
// whether the login is still accepted by Steam is found out by the
// operations that use it, which fail with CodePublishSteamSyncNotLoggedIn.
//
// @name Publish.SteamSync.GetStatus
// @category Publish
// @tags Offline
// @caller client
type PublishSteamSyncGetStatusParams struct {
}

func (p PublishSteamSyncGetStatusParams) Validate() error {
	return nil
}

type PublishSteamSyncGetStatusResult struct {
	// True when a Steam login is stored
	LoggedIn bool `json:"loggedIn"`
	// Steam account name, when logged in
	AccountName string `json:"accountName,omitempty"`
	// 64-bit Steam ID as a string, when logged in
	SteamID string `json:"steamId,omitempty"`
	// True when a publisher Web API key is stored
	HasPublisherKey bool `json:"hasPublisherKey"`
}

// Log in to a Steam account by QR code. Steam's mobile app scans the
// code and the user approves there; no password reaches butler.
//
// A @@PublishSteamSyncLoginChallengeNotification carries the URL to render as a QR
// code, and is sent again whenever Steam rotates the challenge. The
// request returns once the login is approved. Cancel it with
// @@PublishSteamSyncLoginCancelParams.
//
// @name Publish.SteamSync.Login
// @category Publish
// @tags Cancellable
// @caller client
type PublishSteamSyncLoginParams struct {
	// ID that can be later used in @@PublishSteamSyncLoginCancelParams
	ID string `json:"id"`
}

func (p PublishSteamSyncLoginParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type PublishSteamSyncLoginResult struct {
	// Steam account name
	AccountName string `json:"accountName"`
	// 64-bit Steam ID as a string
	SteamID string `json:"steamId"`
}

// Cancel a pending @@PublishSteamSyncLoginParams.
//
// @name Publish.SteamSync.Login.Cancel
// @category Publish
// @caller client
type PublishSteamSyncLoginCancelParams struct {
	// The ID passed to @@PublishSteamSyncLoginParams
	ID string `json:"id"`
}

func (p PublishSteamSyncLoginCancelParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type PublishSteamSyncLoginCancelResult struct {
	DidCancel bool `json:"didCancel"`
}

// Sent during @@PublishSteamSyncLoginParams with the URL to show as a QR code.
// Show the URL as a link too, for people whose phone is this device.
//
// @name Publish.SteamSync.Login.Challenge
// @category Publish
type PublishSteamSyncLoginChallengeNotification struct {
	// The ID passed to @@PublishSteamSyncLoginParams
	ID string `json:"id"`
	// Challenge URL, to be rendered as a QR code
	URL string `json:"url"`
}

// Remove the stored Steam login, publisher key and cached depot keys.
// Nothing is revoked on Steam's side.
//
// @name Publish.SteamSync.Logout
// @category Publish
// @tags Offline
// @caller client
type PublishSteamSyncLogoutParams struct {
}

func (p PublishSteamSyncLogoutParams) Validate() error {
	return nil
}

type PublishSteamSyncLogoutResult struct {
}

// Store a Steam publisher Web API key after checking it with the partner
// API. The key proves which apps the developer controls; syncing is only
// allowed for those. Keys are created at
// https://partner.steamgames.com/pub/groups/ under a publisher group.
//
// @name Publish.SteamSync.SetPublisherKey
// @category Publish
// @caller client
type PublishSteamSyncSetPublisherKeyParams struct {
	// The publisher Web API key
	Key string `json:"key"`
}

func (p PublishSteamSyncSetPublisherKeyParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.Key, validation.Required),
	)
}

type PublishSteamSyncSetPublisherKeyResult struct {
	// Number of apps the key controls
	AppCount int64 `json:"appCount"`
}

// Remove the stored publisher key, keeping the login.
//
// @name Publish.SteamSync.RemovePublisherKey
// @category Publish
// @tags Offline
// @caller client
type PublishSteamSyncRemovePublisherKeyParams struct {
}

func (p PublishSteamSyncRemovePublisherKeyParams) Validate() error {
	return nil
}

type PublishSteamSyncRemovePublisherKeyResult struct {
}

// List the Steam apps the stored publisher key controls.
//
// @name Publish.SteamSync.ListApps
// @category Publish
// @caller client
type PublishSteamSyncListAppsParams struct {
}

func (p PublishSteamSyncListAppsParams) Validate() error {
	return nil
}

type PublishSteamSyncListAppsResult struct {
	Apps []*PublishSteamSyncApp `json:"apps"`
}

// A Steam app the publisher key controls
type PublishSteamSyncApp struct {
	// Steam app ID
	ID int64 `json:"id"`
	// Name on Steam
	Name string `json:"name"`
	// One of game, application, tool, demo, dlc, music
	Type string `json:"type"`
}

// Works out what syncing a Steam app to an itch.io project would do:
// which depots go to which channel, what would be downloaded, and what
// is left out. Nothing is downloaded or pushed. Connects to Steam with
// the stored login, so it takes a few seconds.
//
// The result also lists every branch of the app, so the caller can offer
// a choice and call again with a different branch.
//
// @name Publish.SteamSync.Plan
// @category Publish
// @caller client
type PublishSteamSyncPlanParams struct {
	// Steam app ID
	AppID int64 `json:"appId"`
	// itch.io project in user/slug form, without a channel
	Target string `json:"target"`
	// Steam branch, default "public"
	// @optional
	Branch string `json:"branch"`
	// Password for a private branch
	// @optional
	Password string `json:"password"`
	// Depot ID to channel name, overriding platform detection
	// @optional
	Map map[string]string `json:"map"`
	// Depot IDs to leave out
	// @optional
	Skip []int64 `json:"skip"`
}

func (p PublishSteamSyncPlanParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.AppID, validation.Required),
		validation.Field(&p.Target, validation.Required),
	)
}

type PublishSteamSyncPlanResult struct {
	Plan *PublishSteamSyncPlan `json:"plan"`
}

type PublishSteamSyncPlan struct {
	AppID   int64  `json:"appId"`
	AppName string `json:"appName"`
	// Branch the plan is for
	Branch string `json:"branch"`
	// Steam build ID on that branch, used as the itch.io user version
	BuildID int64  `json:"buildId"`
	Target  string `json:"target"`
	// One itch.io channel per entry
	Channels []*PublishSteamSyncChannel `json:"channels"`
	// Depots left out, with the reason
	Skipped  []*PublishSteamSyncSkippedDepot `json:"skipped"`
	Warnings []string                        `json:"warnings"`
	// Every branch of the app
	Branches []*PublishSteamSyncBranch `json:"branches"`
}

type PublishSteamSyncChannel struct {
	// itch.io channel name, e.g. "windows" or "linux-64"
	Name string `json:"name"`
	// itch.io platform the name maps to, empty when unknown
	OS string `json:"os"`
	// "32" or "64" when the channel is architecture specific
	Arch   string                   `json:"arch"`
	Depots []*PublishSteamSyncDepot `json:"depots"`
	// Bytes on disk once assembled
	Size int64 `json:"size"`
	// Bytes to download from Steam
	Download int64 `json:"download"`
}

type PublishSteamSyncDepot struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Manifest GID as a string
	Manifest string `json:"manifest"`
	Size     int64  `json:"size"`
	Download int64  `json:"download"`
	// True when the depot is copied into every channel
	Shared bool `json:"shared"`
}

type PublishSteamSyncSkippedDepot struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type PublishSteamSyncBranch struct {
	Name    string `json:"name"`
	BuildID int64  `json:"buildId"`
	// @optional
	Description string `json:"description"`
	// True when the branch needs a password
	PasswordRequired bool `json:"passwordRequired"`
	// Unix seconds of the last build on the branch
	TimeUpdated int64 `json:"timeUpdated"`
}

// Syncs a Steam app to an itch.io project: plans, downloads the depots,
// assembles one directory per channel and pushes each, with the Steam
// build ID as the user version. Channels whose latest build already has
// that version are skipped unless Force is set.
//
// The work runs in a `butler steam-sync` worker subprocess, like
// @@PublishPushParams. Progress arrives as notifications: first
// @@PublishSteamSyncPlannedNotification, then
// @@PublishSteamSyncDepotProgressNotification while downloading, then per
// channel @@PublishSteamSyncPushStartedNotification,
// @@PublishSteamSyncBuildAssignedNotification and
// @@PublishSteamSyncPushProgressNotification, or
// @@PublishSteamSyncChannelUpToDateNotification when there is nothing to
// push. Cancel with @@PublishSteamSyncCancelParams.
//
// Downloads are kept in a per-app cache under butler's directory so the
// next sync of the same app only fetches what changed.
//
// @name Publish.SteamSync.Sync
// @category Publish
// @tags Cancellable
// @caller client
type PublishSteamSyncSyncParams struct {
	// ID that can be later used in @@PublishSteamSyncCancelParams
	ID string `json:"id"`
	// itch.io profile to push as
	ProfileID int64 `json:"profileId"`
	// Steam app ID
	AppID int64 `json:"appId"`
	// itch.io project in user/slug form, without a channel
	Target string `json:"target"`
	// Steam branch, default "public"
	// @optional
	Branch string `json:"branch"`
	// Password for a private branch
	// @optional
	Password string `json:"password"`
	// Depot ID to channel name, overriding platform detection
	// @optional
	Map map[string]string `json:"map"`
	// Depot IDs to leave out
	// @optional
	Skip []int64 `json:"skip"`
	// Push even when the channel already has this Steam build
	// @optional
	Force bool `json:"force"`
	// Mark new channels as hidden on creation
	// @optional
	Hidden bool `json:"hidden"`
}

func (p PublishSteamSyncSyncParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
		validation.Field(&p.ProfileID, validation.Required),
		validation.Field(&p.AppID, validation.Required),
		validation.Field(&p.Target, validation.Required),
	)
}

type PublishSteamSyncSyncResult struct {
	// Steam build ID that was synced
	BuildID int64 `json:"buildId"`
	// One entry per channel of the plan
	Channels []*PublishSteamSyncSyncedChannel `json:"channels"`
}

type PublishSteamSyncSyncedChannel struct {
	Channel string `json:"channel"`
	// itch.io build created for the channel, 0 when up to date
	BuildID int64 `json:"buildId"`
	// True when the channel already had this Steam build and was skipped
	UpToDate bool `json:"upToDate"`
}

// Sent once the worker has planned the sync, before any download.
//
// @name Publish.SteamSync.Planned
// @category Publish
type PublishSteamSyncPlannedNotification struct {
	Plan *PublishSteamSyncPlan `json:"plan"`
}

// Download progress for one depot. Depots download one at a time; sum
// TotalBytes over the plan's channels for the whole picture, counting
// shared depots once.
//
// @name Publish.SteamSync.DepotProgress
// @category Publish
type PublishSteamSyncDepotProgressNotification struct {
	DepotID    int64 `json:"depotId"`
	DoneBytes  int64 `json:"doneBytes"`
	TotalBytes int64 `json:"totalBytes"`
}

// The channel's latest build already has this Steam build ID, so it
// is skipped.
//
// @name Publish.SteamSync.ChannelUpToDate
// @category Publish
type PublishSteamSyncChannelUpToDateNotification struct {
	Channel string `json:"channel"`
}

// The channel's directory is assembled and its push is starting.
//
// @name Publish.SteamSync.PushStarted
// @category Publish
type PublishSteamSyncPushStartedNotification struct {
	Channel string `json:"channel"`
}

// The push for a channel has a build ID. Same meaning as
// @@PublishPushBuildAssignedNotification.
//
// @name Publish.SteamSync.BuildAssigned
// @category Publish
type PublishSteamSyncBuildAssignedNotification struct {
	Channel string `json:"channel"`
	BuildID int64  `json:"buildId"`
}

// The push for a channel failed after its build was created. The sync
// stops at the first failed channel.
//
// @name Publish.SteamSync.BuildFailed
// @category Publish
type PublishSteamSyncBuildFailedNotification struct {
	Channel string `json:"channel"`
	BuildID int64  `json:"buildId"`
	Message string `json:"message"`
}

// Push progress for a channel. Fields as in
// @@PublishPushProgressNotification.
//
// @name Publish.SteamSync.PushProgress
// @category Publish
type PublishSteamSyncPushProgressNotification struct {
	Channel       string  `json:"channel"`
	Progress      float64 `json:"progress"`
	ETA           float64 `json:"eta"`
	BPS           float64 `json:"bps"`
	ReadBytes     int64   `json:"readBytes"`
	TotalBytes    int64   `json:"totalBytes"`
	UploadedBytes int64   `json:"uploadedBytes"`
	PatchBytes    int64   `json:"patchBytes"`
}

// Cancels a running @@PublishSteamSyncSyncParams. The worker is killed;
// a push in flight leaves its build in the failed state on itch.io.
//
// @name Publish.SteamSync.Cancel
// @category Publish
// @caller client
type PublishSteamSyncCancelParams struct {
	ID string `json:"id"`
}

func (p PublishSteamSyncCancelParams) Validate() error {
	return validation.ValidateStruct(&p,
		validation.Field(&p.ID, validation.Required),
	)
}

type PublishSteamSyncCancelResult struct {
	DidCancel bool `json:"didCancel"`
}
