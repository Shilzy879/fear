package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

// BotConfig holds configuration for the bot
type BotConfig struct {
	Token           string
	ActivityType    string
	ActivityText    string
	Status          string
	Prefix          string
	LogLevel        string
	MuteDuration    int
	RoleDuration    int
	MaxRoleDuration int
}

// ChannelBackup stores channel data for nuke command
type ChannelBackup struct {
	ID                   string
	GuildID              string
	Name                 string
	Position             int
	Topic                string
	NSFW                 bool
	RateLimitPerUser     int
	ParentID             string // Category ID
	PermissionOverwrites []*discordgo.PermissionOverwrite
}

// RoleGrant stores role grant information
type RoleGrant struct {
	UserID    string
	RoleID    string
	GuildID   string
	ChannelID string
	ExpiresAt time.Time
}

// Global variables
var (
	config         BotConfig
	channelBackups = make(map[string]*ChannelBackup)
	roleGrants     = make(map[string]*RoleGrant) // key: userID_roleID
	grantsFile     = "role_grants.json"
	botMessages    = make(map[string][]string) // channelID -> []messageID
	messagesFile   = "bot_messages.json"
	aliases        = make(map[string]string) // alias -> command
	aliasesFile    = "aliases.json"
	boostSettings  = make(map[string]*BoostSettings) // guildID -> boost settings
	boostFile      = "boost_settings.json"
	channelLocks   = make(map[string]*ChannelBackup) // channelID -> original permissions
	locksFile      = "channel_locks.json"
	backupsFile    = "channel_backups.json"
	deletedMessages = make(map[string][]*DeletedMessage) // channelID -> []deleted messages
	snipeFile      = "deleted_messages.json"
	messageInfo    = make(map[string]*MessageInfo) // messageID -> MessageInfo
	inviteMessages = make(map[string][]string) // channelID -> []messageID
	inviteFile     = "invite_messages.json"
	filteredWords  = make(map[string][]string) // guildID -> []words
	filterFile     = "filtered_words.json"
	antinukeSettings = make(map[string]*AntinukeSettings) // guildID -> antinuke settings
	antinukeFile  = "antinuke_settings.json"
	afkUsers      = make(map[string]*AFKStatus) // userID -> AFK status
	afkFile       = "afk_status.json"
	userBackups   = make(map[string]*UserBackup) // userID_guildID -> user backup
	userBackupsFile = "user_backups.json"
	vcRoles       = make(map[string]string) // guildID -> vcRoleID
	vcRolesFile   = "vc_roles.json"
	
	// Voice channel hours tracking
	vcHours       = make(map[string]*VCHours) // userID_guildID -> VCHours
	vcHoursFile   = "vc_hours.json"
	vcRoleThresholds = make(map[string][]VCRoleThreshold) // guildID -> []VCRoleThreshold
	vcRoleThresholdsFile = "vc_role_thresholds.json"
	userMessages  = make(map[string]*UserMessage) // userID_guildID -> user messages
	userMessagesFile = "user_messages.json"
	roleBlacklist = make(map[string][]string) // guildID -> []roleNames
	roleBlacklistFile = "role_blacklist.json"
	vcSettings = make(map[string]*VCSettings) // guildID -> VCSettings
	vcSettingsFile = "vc_settings.json"
	vcChannels = make(map[string]*VCChannel) // channelID -> VCChannel
	vcChannelsFile = "vc_channels.json"
	
	// Permanent deleted messages storage (for .s command)
	permanentDeletedMessages = make(map[string][]*PermanentDeletedMessage) // guildID -> []PermanentDeletedMessage
	permanentDeletedMessagesFile = "permanent_deleted_messages.json"
	autoroleRoles = make(map[string][]string) // guildID -> []roleID
	autoroleRolesFile = "autorole_roles.json"
	botPrefix = "." // default prefix
	prefixFile = "bot_prefix.json"
	hardbannedUsers = make(map[string][]string) // guildID -> []userID
	hardbannedFile = "hardbanned_users.json"
)

// BoostSettings stores boost message configuration
type BoostSettings struct {
	Enabled   bool   `json:"enabled"`
	ChannelID string `json:"channel_id"`
	Message  string `json:"message"`
	Embed     *discordgo.MessageEmbed `json:"embed,omitempty"`
}

// DeletedMessage stores deleted message information
type DeletedMessage struct {
	Content     string    `json:"content"`
	Author      string    `json:"author"`
	AuthorID    string    `json:"author_id"`
	Timestamp   time.Time `json:"timestamp"`
	ChannelID   string    `json:"channel_id"`
	Attachments []string  `json:"attachments,omitempty"` // URLs of attachments
}

// MessageInfo stores information about messages for snipe functionality
type MessageInfo struct {
	Content     string    `json:"content"`
	Author      string    `json:"author"`
	AuthorID    string    `json:"author_id"`
	Timestamp   time.Time `json:"timestamp"`
	ChannelID   string    `json:"channel_id"`
	Attachments []string  `json:"attachments,omitempty"` // URLs of attachments
}

// AntinukeSettings stores antinuke protection configuration
type AntinukeSettings struct {
	Enabled         bool     `json:"enabled"`
	KickProtection  bool     `json:"kick_protection"`
	BanProtection   bool     `json:"ban_protection"`
	ServerProtection bool    `json:"server_protection"`
	VanityProtection bool    `json:"vanity_protection"`
	BotProtection   bool     `json:"bot_protection"`
	RoleProtection  bool     `json:"role_protection"`
	ChannelProtection bool   `json:"channel_protection"`
	WebhookProtection bool   `json:"webhook_protection"`
	KickThreshold   int      `json:"kick_threshold"`
	KickPunishment  string   `json:"kick_punishment"` // "kick", "ban", or "strip"
	Admins         []string `json:"admins"` // List of user IDs who can manage antinuke
	Owners         []string `json:"owners"` // List of user IDs who have full antinuke owner permissions
}

// AFKStatus stores AFK status information
type AFKStatus struct {
	UserID    string    `json:"user_id"`
	Status    string    `json:"status"`
	StartTime time.Time `json:"start_time"`
}

// UserBackup stores user role and permission data for restoration
type UserBackup struct {
	UserID    string   `json:"user_id"`
	GuildID   string   `json:"guild_id"`
	Roles     []string `json:"roles"`
	Nickname  string   `json:"nickname"`
	Timestamp time.Time `json:"timestamp"`
}


// UserMessage stores user message tracking data
type UserMessage struct {
	UserID    string    `json:"user_id"`
	GuildID   string    `json:"guild_id"`
	Messages  []time.Time `json:"messages"`
}

// PermanentDeletedMessage stores permanently saved deleted messages
type PermanentDeletedMessage struct {
	MessageID   string    `json:"message_id"`
	ChannelID   string    `json:"channel_id"`
	GuildID     string    `json:"guild_id"`
	AuthorID    string    `json:"author_id"`
	AuthorName  string    `json:"author_name"`
	Content     string    `json:"content"`
	Attachments []string  `json:"attachments"` // URLs of saved attachments
	Embeds      []string  `json:"embeds"`      // JSON strings of embeds
	Timestamp   time.Time `json:"timestamp"`
	DeletedAt   time.Time `json:"deleted_at"`
}

// VCSettings stores voice channel generator settings
type VCSettings struct {
	Enabled           bool   `json:"enabled"`
	PublicChannelID   string `json:"public_channel_id"`   // Join to Create channel
	LockedChannelID   string `json:"locked_channel_id"`   // Join to Create 2 channel
	PublicCategoryID  string `json:"public_category_id"`  // Category for public VCs
	LockedCategoryID  string `json:"locked_category_id"`  // Category for locked VCs
}

// VCChannel stores information about a user-created voice channel
type VCChannel struct {
	ChannelID     string   `json:"channel_id"`
	GuildID       string   `json:"guild_id"`
	OwnerID       string   `json:"owner_id"`
	OriginalName  string   `json:"original_name"`
	IsLocked      bool     `json:"is_locked"`
	UserLimit     int      `json:"user_limit"`
	BannedUsers   []string `json:"banned_users"`   // List of banned user IDs
	CreatedAt     int64    `json:"created_at"`
}

// Voice channel hours tracking
type VCHours struct {
	UserID    string    `json:"user_id"`
	GuildID   string    `json:"guild_id"`
	Hours     float64   `json:"hours"`
	LastUpdate time.Time `json:"last_update"`
}

// VC role thresholds
type VCRoleThreshold struct {
	RoleID string  `json:"role_id"`
	Hours  float64 `json:"hours"`
}

// loadConfig loads configuration from environment variables and config.env file
func loadConfig() error {
	// Try to load from .env file first
	if err := godotenv.Load("config.env"); err != nil {
		log.Printf("Warning: Could not load config.env: %v", err)
	}

	// Load configuration
	config.Token = getEnvVar("DISCORD_BOT_TOKEN", "")
	config.ActivityType = getEnvVar("BOT_ACTIVITY_TYPE", "watching")
	config.ActivityText = getEnvVar("BOT_ACTIVITY_TEXT", "for commands")
	config.Status = getEnvVar("BOT_STATUS", "online")
	config.Prefix = getEnvVar("BOT_PREFIX", ".")
	config.LogLevel = getEnvVar("LOG_LEVEL", "info")
	config.MuteDuration = getEnvVarInt("DEFAULT_MUTE_DURATION", 300)
	config.RoleDuration = getEnvVarInt("DEFAULT_ROLE_DURATION", 300)
	config.MaxRoleDuration = getEnvVarInt("MAX_ROLE_DURATION", 86400)

	if config.Token == "" {
		return fmt.Errorf("DISCORD_BOT_TOKEN not found in config.env or environment variables")
	}

	return nil
}

// saveRoleGrants saves active role grants to file
func saveRoleGrants() error {
	data, err := json.Marshal(roleGrants)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(grantsFile, data, 0644)
}

// loadRoleGrants loads active role grants from file
func loadRoleGrants() error {
	data, err := ioutil.ReadFile(grantsFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &roleGrants)
}

// saveInviteMessages saves invite messages to file
func saveInviteMessages() error {
	data, err := json.Marshal(inviteMessages)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(inviteFile, data, 0644)
}

// loadInviteMessages loads invite messages from file
func loadInviteMessages() error {
	data, err := ioutil.ReadFile(inviteFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &inviteMessages)
}

// saveFilteredWords saves filtered words to file
func saveFilteredWords() error {
	data, err := json.Marshal(filteredWords)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(filterFile, data, 0644)
}

// loadFilteredWords loads filtered words from file
func loadFilteredWords() error {
	data, err := ioutil.ReadFile(filterFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &filteredWords)
}

// checkExpiredGrants checks for expired role grants and removes them
func checkExpiredGrants(s *discordgo.Session) {
	now := time.Now()
	var expiredKeys []string
	
	for key, grant := range roleGrants {
		if now.After(grant.ExpiresAt) {
			// Role has expired, remove it
			err := s.GuildMemberRoleRemove(grant.GuildID, grant.UserID, grant.RoleID)
			if err != nil {
				log.Printf("Error removing expired role: %v", err)
			}
			
			// Send expiration message
			expirationEmbed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: the time has expired you have lost <@&%s>", grant.UserID, grant.RoleID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(grant.ChannelID, expirationEmbed)
			if err == nil {
				addBotMessage(grant.ChannelID, msg.ID)
			}
			
			expiredKeys = append(expiredKeys, key)
		}
	}
	
	// Remove expired grants from memory
	for _, key := range expiredKeys {
		delete(roleGrants, key)
	}
	
	// Save updated grants
	if len(expiredKeys) > 0 {
		saveRoleGrants()
	}
}

// saveBotMessages saves bot messages to file
func saveBotMessages() error {
	data, err := json.Marshal(botMessages)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(messagesFile, data, 0644)
}

// saveAliases saves aliases to file
func saveAliases() error {
	data, err := json.Marshal(aliases)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(aliasesFile, data, 0644)
}

// loadAliases loads aliases from file
func loadAliases() error {
	data, err := ioutil.ReadFile(aliasesFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &aliases)
}

// saveBoostSettings saves boost settings to file
func saveBoostSettings() error {
	data, err := json.Marshal(boostSettings)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(boostFile, data, 0644)
}

// loadBoostSettings loads boost settings from file
func loadBoostSettings() error {
	data, err := ioutil.ReadFile(boostFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &boostSettings)
}

// saveChannelLocks saves channel locks to file
func saveChannelLocks() error {
	data, err := json.Marshal(channelLocks)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(locksFile, data, 0644)
}

// loadChannelLocks loads channel locks from file
func loadChannelLocks() error {
	data, err := ioutil.ReadFile(locksFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &channelLocks)
}

// saveChannelBackups saves channel backups to file
func saveChannelBackups() error {
	data, err := json.Marshal(channelBackups)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(backupsFile, data, 0644)
}

// loadChannelBackups loads channel backups from file
func loadChannelBackups() error {
	data, err := ioutil.ReadFile(backupsFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &channelBackups)
}

// saveDeletedMessages saves deleted messages to file
func saveDeletedMessages() error {
	data, err := json.Marshal(deletedMessages)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(snipeFile, data, 0644)
}

// loadDeletedMessages loads deleted messages from file
func loadDeletedMessages() error {
	data, err := ioutil.ReadFile(snipeFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &deletedMessages); err != nil {
		log.Printf("Error parsing deleted messages file, resetting: %v", err)
		// Reset the file by creating an empty map
		deletedMessages = make(map[string][]*DeletedMessage)
		// Save the empty map to fix the corrupted file
		saveDeletedMessages()
		return nil
	}
	
	return nil
}

// saveAntinukeSettings saves antinuke settings to file
func saveAntinukeSettings() error {
	data, err := json.MarshalIndent(antinukeSettings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(antinukeFile, data, 0644)
}

// loadAntinukeSettings loads antinuke settings from file
func loadAntinukeSettings() error {
	data, err := os.ReadFile(antinukeFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &antinukeSettings); err != nil {
		log.Printf("Error parsing antinuke settings file, resetting: %v", err)
		// Reset the file by creating an empty map
		antinukeSettings = make(map[string]*AntinukeSettings)
		// Save the empty map to fix the corrupted file
		saveAntinukeSettings()
		return nil
	}
	
	return nil
}

// saveAFKStatus saves AFK status to file
func saveAFKStatus() error {
	data, err := json.MarshalIndent(afkUsers, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(afkFile, data, 0644)
}

// loadAFKStatus loads AFK status from file
func loadAFKStatus() error {
	data, err := os.ReadFile(afkFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &afkUsers); err != nil {
		log.Printf("Error parsing AFK status file, resetting: %v", err)
		// Reset the file by creating an empty map
		afkUsers = make(map[string]*AFKStatus)
		// Save the empty map to fix the corrupted file
		saveAFKStatus()
		return nil
	}
	
	return nil
}

// saveUserBackups saves user backups to file
func saveUserBackups() error {
	data, err := json.MarshalIndent(userBackups, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(userBackupsFile, data, 0644)
}

// loadUserBackups loads user backups from file
func loadUserBackups() error {
	data, err := os.ReadFile(userBackupsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &userBackups); err != nil {
		log.Printf("Error parsing user backups file, resetting: %v", err)
		// Reset the file by creating an empty map
		userBackups = make(map[string]*UserBackup)
		// Save the empty map to fix the corrupted file
		saveUserBackups()
		return nil
	}
	
	return nil
}

// saveVCRoles saves vc roles to file
func saveVCRoles() error {
	data, err := json.MarshalIndent(vcRoles, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(vcRolesFile, data, 0644)
}

// loadVCRoles loads vc roles from file
func loadVCRoles() error {
	data, err := os.ReadFile(vcRolesFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &vcRoles); err != nil {
		log.Printf("Error parsing vc roles file, resetting: %v", err)
		// Reset the file by creating an empty map
		vcRoles = make(map[string]string)
		// Save the empty map to fix the corrupted file
		saveVCRoles()
		return nil
	}
	
	return nil
}

// saveVCHours saves vc hours to file
func saveVCHours() error {
	data, err := json.MarshalIndent(vcHours, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(vcHoursFile, data, 0644)
}

// loadVCHours loads vc hours from file
func loadVCHours() error {
	data, err := os.ReadFile(vcHoursFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			vcHours = make(map[string]*VCHours)
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &vcHours); err != nil {
		log.Printf("Error parsing vc hours file, resetting: %v", err)
		// Reset the file by creating an empty map
		vcHours = make(map[string]*VCHours)
		// Save the empty map to fix the corrupted file
		saveVCHours()
		return nil
	}
	
	return nil
}

// saveVCRoleThresholds saves vc role thresholds to file
func saveVCRoleThresholds() error {
	data, err := json.MarshalIndent(vcRoleThresholds, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(vcRoleThresholdsFile, data, 0644)
}

// loadVCRoleThresholds loads vc role thresholds from file
func loadVCRoleThresholds() error {
	data, err := os.ReadFile(vcRoleThresholdsFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			vcRoleThresholds = make(map[string][]VCRoleThreshold)
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &vcRoleThresholds); err != nil {
		log.Printf("Error parsing vc role thresholds file, resetting: %v", err)
		// Reset the file by creating an empty map
		vcRoleThresholds = make(map[string][]VCRoleThreshold)
		// Save the empty map to fix the corrupted file
		saveVCRoleThresholds()
		return nil
	}
	
	return nil
}


// saveUserMessages saves user messages to file
func saveUserMessages() error {
	data, err := json.MarshalIndent(userMessages, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(userMessagesFile, data, 0644)
}

// loadUserMessages loads user messages from file
func loadUserMessages() error {
	data, err := os.ReadFile(userMessagesFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	// Check if file is empty or contains invalid JSON
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &userMessages); err != nil {
		log.Printf("Error parsing user messages file, resetting: %v", err)
		// Reset the file by creating an empty map
		userMessages = make(map[string]*UserMessage)
		// Save the empty map to fix the corrupted file
		saveUserMessages()
		return nil
	}
	
	return nil
}

// saveRoleBlacklist saves role blacklist to file
func saveRoleBlacklist() error {
	data, err := json.MarshalIndent(roleBlacklist, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(roleBlacklistFile, data, 0644)
}

// loadRoleBlacklist loads role blacklist from file
func loadRoleBlacklist() error {
	data, err := os.ReadFile(roleBlacklistFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			roleBlacklist = make(map[string][]string)
			return nil
		}
		return err
	}
	
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &roleBlacklist); err != nil {
		log.Printf("Error parsing role blacklist file, resetting: %v", err)
		// Reset the file by creating an empty map
		roleBlacklist = make(map[string][]string)
		// Save the empty map to fix the corrupted file
		saveRoleBlacklist()
		return nil
	}
	
	return nil
}

// isRoleBlacklisted checks if a role name is blacklisted for a guild
func isRoleBlacklisted(guildID, roleName string) bool {
	blacklistedRoles, exists := roleBlacklist[guildID]
	if !exists {
		return false
	}
	
	for _, blacklistedRole := range blacklistedRoles {
		if strings.EqualFold(blacklistedRole, roleName) {
			return true
		}
	}
	
	return false
}

// saveVCSettings saves VC settings to file
func saveVCSettings() error {
	data, err := json.MarshalIndent(vcSettings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(vcSettingsFile, data, 0644)
}

// loadVCSettings loads VC settings from file
func loadVCSettings() error {
	data, err := os.ReadFile(vcSettingsFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			vcSettings = make(map[string]*VCSettings)
			return nil
		}
		return err
	}
	
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &vcSettings); err != nil {
		log.Printf("Error parsing VC settings file, resetting: %v", err)
		// Reset the file by creating an empty map
		vcSettings = make(map[string]*VCSettings)
		// Save the empty map to fix the corrupted file
		saveVCSettings()
		return nil
	}
	
	return nil
}

// saveVCChannels saves VC channels to file
func saveVCChannels() error {
	data, err := json.MarshalIndent(vcChannels, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(vcChannelsFile, data, 0644)
}

func saveAutoroleRoles() error {
	data, err := json.MarshalIndent(autoroleRoles, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(autoroleRolesFile, data, 0644)
}

func loadAutoroleRoles() error {
	data, err := os.ReadFile(autoroleRolesFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			autoroleRoles = make(map[string][]string)
			return nil
		}
		return err
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &autoroleRoles); err != nil {
		log.Printf("Error parsing autorole roles file, resetting: %v", err)
		// Reset the file by creating an empty map
		autoroleRoles = make(map[string][]string)
		// Save the empty map to fix the corrupted file
		saveAutoroleRoles()
		return nil
	}
	
	return nil
}

func saveBotPrefix() error {
	data, err := json.MarshalIndent(botPrefix, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(prefixFile, data, 0644)
}

func loadBotPrefix() error {
	data, err := os.ReadFile(prefixFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, use default prefix
			botPrefix = "."
			return nil
		}
		return err
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &botPrefix); err != nil {
		log.Printf("Error parsing bot prefix file, resetting: %v", err)
		// Reset the file by using default prefix
		botPrefix = "."
		// Save the default prefix to fix the corrupted file
		saveBotPrefix()
		return nil
	}
	
	return nil
}

func saveHardbannedUsers() error {
	data, err := json.MarshalIndent(hardbannedUsers, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(hardbannedFile, data, 0644)
}

func loadHardbannedUsers() error {
	data, err := os.ReadFile(hardbannedFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			hardbannedUsers = make(map[string][]string)
			return nil
		}
		return err
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &hardbannedUsers); err != nil {
		log.Printf("Error parsing hardbanned users file, resetting: %v", err)
		// Reset the file by creating an empty map
		hardbannedUsers = make(map[string][]string)
		// Save the empty map to fix the corrupted file
		saveHardbannedUsers()
		return nil
	}
	
	return nil
}

// loadVCChannels loads VC channels from file
func loadVCChannels() error {
	data, err := os.ReadFile(vcChannelsFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			vcChannels = make(map[string]*VCChannel)
			return nil
		}
		return err
	}
	
	if len(data) == 0 {
		return nil
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &vcChannels); err != nil {
		log.Printf("Error parsing VC channels file, resetting: %v", err)
		// Reset the file by creating an empty map
		vcChannels = make(map[string]*VCChannel)
		// Save the empty map to fix the corrupted file
		saveVCChannels()
		return nil
	}
	
	return nil
}

// backupAllUsers proactively backs up all users in all guilds with parallel processing
func backupAllUsers(s *discordgo.Session) {
	log.Printf("Starting proactive user backup with parallel processing...")
	
	// Clear existing backups to avoid cross-guild contamination
	userBackups = make(map[string]*UserBackup)
	
	// Use worker pool pattern for parallel processing
	numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
	if numWorkers > len(s.State.Guilds) {
		numWorkers = len(s.State.Guilds)
	}
	
	guildChan := make(chan *discordgo.Guild, len(s.State.Guilds))
	var wg sync.WaitGroup
	var mu sync.Mutex
	
	// Start workers
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for guild := range guildChan {
				members, err := s.GuildMembers(guild.ID, "", 1000) // Get up to 1000 members
				if err != nil {
					log.Printf("Worker %d: Error getting members for guild %s: %v", workerID, guild.Name, err)
					continue
				}
				
				// Process members in parallel batches
				memberChan := make(chan *discordgo.Member, len(members))
				var memberWg sync.WaitGroup
				
				// Start member processing workers
				numMemberWorkers := runtime.NumCPU()
				if numMemberWorkers > len(members) {
					numMemberWorkers = len(members)
				}
				
				for j := 0; j < numMemberWorkers; j++ {
					memberWg.Add(1)
					go func() {
						defer memberWg.Done()
						for member := range memberChan {
							// Skip bots
							if member.User.Bot {
								continue
							}
							
							backupKey := fmt.Sprintf("%s_%s", member.User.ID, guild.ID)
							
							// Create or update backup with all roles (up to 100)
							backup := &UserBackup{
								UserID:    member.User.ID,
								GuildID:   guild.ID,
								Roles:     member.Roles, // This captures all roles the user has
								Nickname:  member.Nick,
								Timestamp: time.Now(),
							}
							
							// Thread-safe backup storage
							mu.Lock()
							userBackups[backupKey] = backup
							mu.Unlock()
							
							// Log role count for debugging (less verbose)
							if len(member.Roles) > 0 && len(member.Roles) > 5 { // Only log users with many roles
								log.Printf("Backed up user %s with %d roles", member.User.Username, len(member.Roles))
							}
						}
					}()
				}
				
				// Send members to workers
				for _, member := range members {
					memberChan <- member
				}
				close(memberChan)
				memberWg.Wait()
				
				log.Printf("Worker %d: Backed up %d users from guild %s", workerID, len(members), guild.Name)
			}
		}(i)
	}
	
	// Send guilds to workers
	for _, guild := range s.State.Guilds {
		guildChan <- guild
	}
	close(guildChan)
	
	// Wait for all workers to complete
	wg.Wait()
	
	// Save all backups
	saveUserBackups()
	log.Printf("Proactive backup completed - %d total user backups", len(userBackups))
}

// getOrCreateVCRole gets or creates the vc role for a guild
func getOrCreateVCRole(s *discordgo.Session, guildID string) (string, error) {
	// Check if we already have the vc role ID stored
	if roleID, exists := vcRoles[guildID]; exists {
		// Verify the role still exists
		if _, err := s.State.Role(guildID, roleID); err == nil {
			return roleID, nil
		}
		// Role doesn't exist anymore, remove from our map
		delete(vcRoles, guildID)
		saveVCRoles()
	}
	
	// Create the vc role
	mentionable := true
	hoist := false
	role, err := s.GuildRoleCreate(guildID, &discordgo.RoleParams{
		Name: "vc",
		Color: new(int), // Default color
		Mentionable: &mentionable,
		Hoist: &hoist,
	})
	if err != nil {
		return "", err
	}
	
	// Store the role ID
	vcRoles[guildID] = role.ID
	saveVCRoles()
	
	log.Printf("Created vc role for guild %s: %s", guildID, role.ID)
	return role.ID, nil
}

// getOrCreateLoveRole gets the love role ID or creates it if it doesn't exist
func getOrCreateLoveRole(s *discordgo.Session, guildID string) (string, error) {
	// Get all roles in the guild
	roles, err := s.GuildRoles(guildID)
	if err != nil {
		return "", err
	}
	
	// Check if "love" role exists
	for _, role := range roles {
		if strings.ToLower(role.Name) == "love" {
			return role.ID, nil
		}
	}
	
	// Create the love role
	mentionable := true
	hoist := false
	role, err := s.GuildRoleCreate(guildID, &discordgo.RoleParams{
		Name: "love",
		Color: new(int), // Default color
		Mentionable: &mentionable,
		Hoist: &hoist,
	})
	if err != nil {
		return "", err
	}
	
	log.Printf("Created love role for guild %s: %s", guildID, role.ID)
	return role.ID, nil
}

// loadBotMessages loads bot messages from file
func loadBotMessages() error {
	data, err := ioutil.ReadFile(messagesFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist yet, that's okay
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &botMessages)
}

// addBotMessage adds a bot message to tracking
func addBotMessage(channelID, messageID string) {
	botMessages[channelID] = append(botMessages[channelID], messageID)
	// Batch save operations to reduce file I/O
	go func() {
		time.Sleep(1 * time.Second) // Debounce saves
		saveBotMessages()
	}()
}

// clearBotMessages clears all bot messages in a channel (tracked and untracked)
func clearBotMessages(s *discordgo.Session, channelID string) {
	var messageIDs []string
	
	// First, add tracked messages to deletion list
	if messages, exists := botMessages[channelID]; exists {
		messageIDs = append(messageIDs, messages...)
		// Clear the channel's messages from tracking
		delete(botMessages, channelID)
		saveBotMessages()
	}
	
	// Fetch recent messages and collect ALL bot message IDs
	messages, err := s.ChannelMessages(channelID, 100, "", "", "")
	if err != nil {
		log.Printf("Error fetching channel messages: %v", err)
		return
	}
	
	// Collect all bot message IDs (from any bot, not just our bot)
	for _, msg := range messages {
		if msg.Author.Bot {
			messageIDs = append(messageIDs, msg.ID)
		}
	}
	
	// Delete all messages in parallel with CPU-optimized concurrency
	if len(messageIDs) > 0 {
		numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
		if numWorkers > len(messageIDs) {
			numWorkers = len(messageIDs)
		}
		
		messageChan := make(chan string, len(messageIDs))
		var wg sync.WaitGroup
		
		// Start workers
		for i := 0; i < numWorkers; i++ {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for messageID := range messageChan {
					err := s.ChannelMessageDelete(channelID, messageID)
					if err != nil {
						log.Printf("Worker %d: Error deleting bot message %s: %v", workerID, messageID, err)
					}
				}
			}(i)
		}
		
		// Send messages to workers
		for _, messageID := range messageIDs {
			messageChan <- messageID
		}
		close(messageChan)
		wg.Wait()
	}
}

// getEnvVar gets an environment variable with a default value
func getEnvVar(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvVarInt gets an environment variable as integer with a default value
func getEnvVarInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// formatDuration formats a duration into a human-readable string
func formatDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.0f seconds", d.Seconds())
	} else if d < time.Hour {
		minutes := int(d.Minutes())
		if minutes == 1 {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", minutes)
	} else if d < 24*time.Hour {
		hours := int(d.Hours())
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	} else {
		days := int(d.Hours() / 24)
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
}

// getActivityType converts string to Discord activity type
func getActivityType(activityType string) discordgo.ActivityType {
	switch strings.ToLower(activityType) {
	case "playing":
		return discordgo.ActivityTypeGame
	case "listening":
		return discordgo.ActivityTypeListening
	case "streaming":
		return discordgo.ActivityTypeStreaming
	case "watching":
		return discordgo.ActivityTypeWatching
	default:
		return discordgo.ActivityTypeWatching
	}
}

// getStatus converts string to Discord status
func getStatus(status string) discordgo.Status {
	switch strings.ToLower(status) {
	case "online":
		return discordgo.StatusOnline
	case "idle":
		return discordgo.StatusIdle
	case "dnd":
		return discordgo.StatusDoNotDisturb
	case "invisible":
		return discordgo.StatusInvisible
	default:
		return discordgo.StatusOnline
	}
}

// readyHandler handles the ready event
func readyHandler(s *discordgo.Session, event *discordgo.Ready) {
	log.Printf("Bot logged in as %s!", event.User.Username)
	log.Println("Bot is ready and listening for commands...")

	// Load existing role grants
	if err := loadRoleGrants(); err != nil {
		log.Printf("Error loading role grants: %v", err)
	} else {
		log.Printf("Loaded %d active role grants", len(roleGrants))
	}

	// Load existing bot messages
	if err := loadBotMessages(); err != nil {
		log.Printf("Error loading bot messages: %v", err)
	} else {
		totalMessages := 0
		for _, messages := range botMessages {
			totalMessages += len(messages)
		}
		log.Printf("Loaded %d tracked bot messages across %d channels", totalMessages, len(botMessages))
	}

	// Load existing aliases
	if err := loadAliases(); err != nil {
		log.Printf("Error loading aliases: %v", err)
	} else {
		log.Printf("Loaded %d aliases", len(aliases))
	}

	// Load existing boost settings
	if err := loadBoostSettings(); err != nil {
		log.Printf("Error loading boost settings: %v", err)
	} else {
		log.Printf("Loaded boost settings for %d guilds", len(boostSettings))
	}

	// Load existing channel locks
	if err := loadChannelLocks(); err != nil {
		log.Printf("Error loading channel locks: %v", err)
	} else {
		log.Printf("Loaded %d channel locks", len(channelLocks))
	}

	// Load existing channel backups
	if err := loadChannelBackups(); err != nil {
		log.Printf("Error loading channel backups: %v", err)
	} else {
		log.Printf("Loaded %d channel backups", len(channelBackups))
	}

	// Load existing deleted messages
	if err := loadDeletedMessages(); err != nil {
		log.Printf("Error loading deleted messages: %v", err)
	} else {
		totalMessages := 0
		for _, messages := range deletedMessages {
			totalMessages += len(messages)
		}
		log.Printf("Loaded %d deleted messages across %d channels", totalMessages, len(deletedMessages))
	}

	// Load existing invite messages
	if err := loadInviteMessages(); err != nil {
		log.Printf("Error loading invite messages: %v", err)
	} else {
		totalMessages := 0
		for _, messages := range inviteMessages {
			totalMessages += len(messages)
		}
		log.Printf("Loaded %d invite messages across %d channels", totalMessages, len(inviteMessages))
	}

	// Load existing filtered words
	if err := loadFilteredWords(); err != nil {
		log.Printf("Error loading filtered words: %v", err)
	} else {
		totalWords := 0
		for _, words := range filteredWords {
			totalWords += len(words)
		}
		log.Printf("Loaded %d filtered words across %d guilds", totalWords, len(filteredWords))
	}

	// Load existing antinuke settings
	if err := loadAntinukeSettings(); err != nil {
		log.Printf("Error loading antinuke settings: %v", err)
	} else {
		log.Printf("Loaded antinuke settings for %d guilds", len(antinukeSettings))
	}

	// Load existing AFK status
	if err := loadAFKStatus(); err != nil {
		log.Printf("Error loading AFK status: %v", err)
	} else {
		log.Printf("Loaded AFK status for %d users", len(afkUsers))
	}
	
	// Load existing user backups
	if err := loadUserBackups(); err != nil {
		log.Printf("Error loading user backups: %v", err)
	} else {
		log.Printf("Loaded user backups for %d users", len(userBackups))
	}
	
	// Load existing vc roles
	if err := loadVCRoles(); err != nil {
		log.Printf("Error loading vc roles: %v", err)
	} else {
		log.Printf("Loaded vc roles for %d guilds", len(vcRoles))
	}
	
	// Load existing vc hours
	if err := loadVCHours(); err != nil {
		log.Printf("Error loading vc hours: %v", err)
	} else {
		log.Printf("Loaded vc hours for %d users", len(vcHours))
	}
	
	// Load existing vc role thresholds
	if err := loadVCRoleThresholds(); err != nil {
		log.Printf("Error loading vc role thresholds: %v", err)
	} else {
		log.Printf("Loaded vc role thresholds for %d guilds", len(vcRoleThresholds))
	}
	
	
	// Load existing user messages
	if err := loadUserMessages(); err != nil {
		log.Printf("Error loading user messages: %v", err)
	} else {
		log.Printf("Loaded user messages for %d users", len(userMessages))
	}
	
	// Load existing role blacklist
	if err := loadRoleBlacklist(); err != nil {
		log.Printf("Error loading role blacklist: %v", err)
	} else {
		log.Printf("Loaded role blacklist for %d guilds", len(roleBlacklist))
	}
	
	// Load existing VC settings
	if err := loadVCSettings(); err != nil {
		log.Printf("Error loading VC settings: %v", err)
	} else {
		log.Printf("Loaded VC settings for %d guilds", len(vcSettings))
	}
	
	// Load existing VC channels
	if err := loadVCChannels(); err != nil {
		log.Printf("Error loading VC channels: %v", err)
	} else {
		log.Printf("Loaded VC channels for %d channels", len(vcChannels))
	}
	
	// Load autorole roles
	if err := loadAutoroleRoles(); err != nil {
		log.Printf("Error loading autorole roles: %v", err)
	} else {
		log.Printf("Loaded autorole roles for %d guilds", len(autoroleRoles))
	}
	
	// Load bot prefix
	if err := loadBotPrefix(); err != nil {
		log.Printf("Error loading bot prefix: %v", err)
	} else {
		log.Printf("Loaded bot prefix: %s", botPrefix)
	}
	
	// Load hardbanned users
	if err := loadHardbannedUsers(); err != nil {
		log.Printf("Error loading hardbanned users: %v", err)
	} else {
		log.Printf("Loaded hardbanned users for %d guilds", len(hardbannedUsers))
	}
	
	// Load permanent deleted messages
	if err := loadPermanentDeletedMessages(); err != nil {
		log.Printf("Error loading permanent deleted messages: %v", err)
	} else {
		log.Printf("Loaded permanent deleted messages for %d guilds", len(permanentDeletedMessages))
	}

	// Check for expired grants immediately
	checkExpiredGrants(s)
	
	// Run immediate backup of all current users
	go func() {
		time.Sleep(5 * time.Second) // Wait 5 seconds for bot to fully initialize
		backupAllUsers(s)
	}()

	// Start periodic checker for expired grants (every minute)
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		
		for range ticker.C {
			checkExpiredGrants(s)
		}
	}()
	
	// Start periodic user backup system (every 5 minutes for better performance)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		
		for range ticker.C {
			backupAllUsers(s)
		}
	}()
	
	// Start CPU performance monitoring
	monitorCPUPerformance()
	
	// Start cache preloading
	preloadCache(s)
	
	// Start cache cleanup (evict old entries)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		
		for range ticker.C {
			// Clean up old guild cache entries
			guildCacheMutex.Lock()
			now := time.Now()
			for guildID, cacheTime := range guildCacheTime {
				if now.Sub(cacheTime) > 10*time.Minute {
					delete(guildCache, guildID)
					delete(guildCacheTime, guildID)
				}
			}
			guildCacheMutex.Unlock()
			
			// Clean up old role cache entries
			roleCacheMutex.Lock()
			for guildID, cacheTime := range roleCacheTime {
				if now.Sub(cacheTime) > 5*time.Minute {
					delete(roleCache, guildID)
					delete(roleCacheTime, guildID)
				}
			}
			roleCacheMutex.Unlock()
			
			log.Printf("Cache cleanup completed - Guild cache: %d, Role cache: %d", len(guildCache), len(roleCache))
		}
	}()

	// No slash commands needed - using message commands only

	// Set bot status
	s.UpdateStatusComplex(discordgo.UpdateStatusData{
		Status: string(getStatus(config.Status)),
		Activities: []*discordgo.Activity{
			{
				Name: config.ActivityText,
				Type: getActivityType(config.ActivityType),
			},
		},
	})
}

// Guild cache to avoid repeated API calls
var guildCache = make(map[string]*discordgo.Guild)
var guildCacheTime = make(map[string]time.Time)
var guildCacheMutex sync.RWMutex

// Role cache to avoid repeated API calls
var roleCache = make(map[string][]*discordgo.Role)
var roleCacheTime = make(map[string]time.Time)
var roleCacheMutex sync.RWMutex

// Memory pools for frequent allocations
var (
	embedPool = sync.Pool{
		New: func() interface{} {
			return &discordgo.MessageEmbed{}
		},
	}
	messageSendPool = sync.Pool{
		New: func() interface{} {
			return &discordgo.MessageSend{}
		},
	}
	channelEditPool = sync.Pool{
		New: func() interface{} {
			return &discordgo.ChannelEdit{}
		},
	}
)

// Goroutine pool for better resource management
type GoroutinePool struct {
	workers chan struct{}
}

func NewGoroutinePool(size int) *GoroutinePool {
	return &GoroutinePool{
		workers: make(chan struct{}, size),
	}
}

func (p *GoroutinePool) Submit(fn func()) {
	p.workers <- struct{}{} // Acquire
	go func() {
		defer func() { <-p.workers }() // Release
		fn()
	}()
}

// Global goroutine pool
var globalPool *GoroutinePool

// Batch processor for API calls
type BatchProcessor struct {
	batchSize int
	delay     time.Duration
	queue     chan func()
	mu        sync.Mutex
}

func NewBatchProcessor(batchSize int, delay time.Duration) *BatchProcessor {
	bp := &BatchProcessor{
		batchSize: batchSize,
		delay:     delay,
		queue:     make(chan func(), batchSize*2),
	}
	
	// Start batch processor
	go bp.processBatches()
	return bp
}

func (bp *BatchProcessor) processBatches() {
	ticker := time.NewTicker(bp.delay)
	defer ticker.Stop()
	
	var batch []func()
	
	for {
		select {
		case fn := <-bp.queue:
			batch = append(batch, fn)
			if len(batch) >= bp.batchSize {
				bp.executeBatch(batch)
				batch = batch[:0] // Reset slice
			}
		case <-ticker.C:
			if len(batch) > 0 {
				bp.executeBatch(batch)
				batch = batch[:0] // Reset slice
			}
		}
	}
}

func (bp *BatchProcessor) executeBatch(batch []func()) {
	for _, fn := range batch {
		globalPool.Submit(fn)
	}
}

func (bp *BatchProcessor) Submit(fn func()) {
	select {
	case bp.queue <- fn:
	default:
		// Queue full, execute immediately
		globalPool.Submit(fn)
	}
}

// Global batch processor
var globalBatchProcessor *BatchProcessor

// Spam detection and auto-clear system
type SpamDetector struct {
	userMessages map[string][]time.Time
	mu           sync.RWMutex
	threshold    int
	timeWindow   time.Duration
}

func NewSpamDetector(threshold int, timeWindow time.Duration) *SpamDetector {
	return &SpamDetector{
		userMessages: make(map[string][]time.Time),
		threshold:    threshold,
		timeWindow:   timeWindow,
	}
}

func (sd *SpamDetector) CheckSpam(userID string) bool {
	sd.mu.Lock()
	defer sd.mu.Unlock()
	
	now := time.Now()
	userKey := userID
	
	// Clean old messages
	if messages, exists := sd.userMessages[userKey]; exists {
		var recentMessages []time.Time
		for _, msgTime := range messages {
			if now.Sub(msgTime) <= sd.timeWindow {
				recentMessages = append(recentMessages, msgTime)
			}
		}
		sd.userMessages[userKey] = recentMessages
	}
	
	// Add current message
	sd.userMessages[userKey] = append(sd.userMessages[userKey], now)
	
	// Check if spam threshold exceeded
	return len(sd.userMessages[userKey]) >= sd.threshold
}

func (sd *SpamDetector) ClearUser(userID string) {
	sd.mu.Lock()
	defer sd.mu.Unlock()
	delete(sd.userMessages, userID)
}

// Global spam detector (5 messages in 10 seconds = spam)
var globalSpamDetector = NewSpamDetector(5, 10*time.Second)

// isServerOwner checks if the user is the server owner with caching
func isServerOwner(s *discordgo.Session, guildID, userID string) bool {
	guildCacheMutex.RLock()
	if guild, exists := guildCache[guildID]; exists {
		// Check if cache is still valid (5 minutes)
		if time.Since(guildCacheTime[guildID]) < 5*time.Minute {
			guildCacheMutex.RUnlock()
			return userID == guild.OwnerID
		}
	}
	guildCacheMutex.RUnlock()
	
	// Fetch fresh data
	guild, err := s.Guild(guildID)
	if err != nil {
		log.Printf("Error fetching guild: %v", err)
		return false
	}
	
	// Update cache
	guildCacheMutex.Lock()
	guildCache[guildID] = guild
	guildCacheTime[guildID] = time.Now()
	guildCacheMutex.Unlock()
	
	return userID == guild.OwnerID
}


// getCachedGuildRoles gets guild roles with caching
func getCachedGuildRoles(s *discordgo.Session, guildID string) ([]*discordgo.Role, error) {
	roleCacheMutex.RLock()
	if roles, exists := roleCache[guildID]; exists {
		// Check if cache is still valid (2 minutes)
		if time.Since(roleCacheTime[guildID]) < 2*time.Minute {
			roleCacheMutex.RUnlock()
			return roles, nil
		}
	}
	roleCacheMutex.RUnlock()
	
	// Fetch fresh data
	roles, err := s.GuildRoles(guildID)
	if err != nil {
		return nil, err
	}
	
	// Update cache
	roleCacheMutex.Lock()
	roleCache[guildID] = roles
	roleCacheTime[guildID] = time.Now()
	roleCacheMutex.Unlock()
	
	return roles, nil
}

// monitorCPUPerformance logs CPU usage and performance metrics
func monitorCPUPerformance() {
	go func() {
		ticker := time.NewTicker(30 * time.Second) // Check every 30 seconds
		defer ticker.Stop()
		
		for range ticker.C {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			
			log.Printf("CPU Performance - Goroutines: %d, Memory: %d MB, GC Cycles: %d", 
				runtime.NumGoroutine(), 
				m.Alloc/1024/1024, 
				m.NumGC)
		}
	}()
}

// preloadCache preloads frequently accessed data
func preloadCache(s *discordgo.Session) {
	go func() {
		// Preload guild data for all guilds
		for _, guild := range s.State.Guilds {
			// Preload guild info
			isServerOwner(s, guild.ID, "dummy") // This will cache the guild
			
			// Preload roles for each guild
			getCachedGuildRoles(s, guild.ID)
		}
		log.Printf("Cache preloading completed for %d guilds", len(s.State.Guilds))
	}()
}

// Helper function to check if a user can perform actions on another user based on role hierarchy
func canPerformActionOnUser(s *discordgo.Session, guildID, actorID, targetID string) bool {
	// Server owner can perform actions on anyone
	if isServerOwner(s, guildID, actorID) {
		return true
	}
	
	// Antinuke admins can give themselves roles, but still need to respect role hierarchy
	if actorID == targetID && isAntinukeAdmin(s, guildID, actorID) {
		// For self-role assignment, we'll check this in the role command itself
		// This allows the role command to handle the special case
		return true
	}
	
	// Can't perform actions on yourself (unless you're an antinuke admin)
	if actorID == targetID {
		return false
	}
	
	// Can't perform actions on server owner
	if isServerOwner(s, guildID, targetID) {
		return false
	}
	
	// Get guild members
	actorMember, err := s.GuildMember(guildID, actorID)
	if err != nil {
		return false
	}
	
	targetMember, err := s.GuildMember(guildID, targetID)
	if err != nil {
		return false
	}
	
	// Get guild roles
	guild, err := s.Guild(guildID)
	if err != nil {
		return false
	}
	
	// Find highest role for each user
	actorHighestPos := -1
	targetHighestPos := -1
	
	for _, role := range guild.Roles {
		// Check if actor has this role
		for _, actorRoleID := range actorMember.Roles {
			if role.ID == actorRoleID && role.Position > actorHighestPos {
				actorHighestPos = role.Position
			}
		}
		
		// Check if target has this role
		for _, targetRoleID := range targetMember.Roles {
			if role.ID == targetRoleID && role.Position > targetHighestPos {
				targetHighestPos = role.Position
			}
		}
	}
	
	// Actor can only perform actions on users with lower or equal role position
	return actorHighestPos > targetHighestPos
}

// Helper function to send role hierarchy error message
func sendRoleHierarchyError(s *discordgo.Session, channelID, actorID, targetID string) {
	embed := &discordgo.MessageEmbed{
		Color:       0x2B2D31,
		Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: you cannot perform this action due to role hierarchy!", actorID),
	}
	
	s.ChannelMessageSendEmbed(channelID, embed)
}

// Helper function to check if antinuke admin can assign themselves a specific role
func canAntinukeAdminAssignSelfRole(s *discordgo.Session, guildID, userID, roleID string) bool {
	// Get guild roles
	guild, err := s.Guild(guildID)
	if err != nil {
		return false
	}
	
	// Find the role they want to assign
	var targetRole *discordgo.Role
	for _, role := range guild.Roles {
		if role.ID == roleID {
			targetRole = role
			break
		}
	}
	
	if targetRole == nil {
		return false
	}
	
	// Find the "*" role (highest role they can assign)
	var starRole *discordgo.Role
	for _, role := range guild.Roles {
		if role.Name == "*" {
			starRole = role
			break
		}
	}
	
	// If no "*" role exists, they can assign any role
	if starRole == nil {
		return true
	}
	
	// Antinuke admins can only assign themselves roles at or below the "*" role position
	return targetRole.Position <= starRole.Position
}

// Helper function to check if a string contains only numbers
func isNumericOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, char := range s {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

// Helper function to extract user ID from mention, ID, or username
func extractUserID(s *discordgo.Session, guildID, userInput string) (string, string) {
	// Check if it's a user mention
	if strings.HasPrefix(userInput, "<@") && strings.HasSuffix(userInput, ">") {
		userID := strings.TrimPrefix(strings.TrimSuffix(userInput, ">"), "<@")
		if strings.HasPrefix(userID, "!") {
			userID = strings.TrimPrefix(userID, "!")
		}
		return userID, userInput
	}
	
	// Check if it's a direct user ID (numeric)
	if len(userInput) >= 17 && len(userInput) <= 20 {
		isNumeric := true
		for _, char := range userInput {
			if char < '0' || char > '9' {
				isNumeric = false
				break
			}
		}
		if isNumeric {
			return userInput, "<@" + userInput + ">"
		}
	}
	
	// Try to find user by username
	members, err := s.GuildMembers(guildID, "", 1000)
	if err == nil {
		for _, member := range members {
			if strings.EqualFold(member.User.Username, userInput) {
				return member.User.ID, "<@" + member.User.ID + ">"
			}
		}
	}
	
	return "", ""
}

// sendPermissionError sends a permission error embed
func sendPermissionError(s *discordgo.Session, channelID, userID string) {
	embed := &discordgo.MessageEmbed{
		Color:       0x2B2D31,
		Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: you do not have permission to run this", userID),
	}

	msg, err := s.ChannelMessageSendEmbed(channelID, embed)
	if err == nil {
		addBotMessage(channelID, msg.ID)
	}
}

// isAntinukeAdmin checks if the user is an antinuke admin or server owner
func isAntinukeAdmin(s *discordgo.Session, guildID, userID string) bool {
	// Server owner can always manage antinuke
	if isServerOwner(s, guildID, userID) {
		return true
	}
	
	// Check if user is in the antinuke admins list
	settings, exists := antinukeSettings[guildID]
	if !exists {
		return false
	}
	
	for _, adminID := range settings.Admins {
		if adminID == userID {
			return true
		}
	}
	
	return false
}

// isAntinukeOwner checks if the user is an antinuke owner, admin, or server owner
func isAntinukeOwner(s *discordgo.Session, guildID, userID string) bool {
	// Server owner can always manage everything
	if isServerOwner(s, guildID, userID) {
		return true
	}
	
	// Check if user is in the antinuke owners list
	settings, exists := antinukeSettings[guildID]
	if !exists {
		return false
	}
	
	for _, ownerID := range settings.Owners {
		if ownerID == userID {
			return true
		}
	}
	
	// Also check if user is an antinuke admin
	return isAntinukeAdmin(s, guildID, userID)
}

// isAntinukeOwnerOnly checks if the user is an antinuke owner or server owner (NOT admins)
func isAntinukeOwnerOnly(s *discordgo.Session, guildID, userID string) bool {
	// Server owner can always manage everything
	if isServerOwner(s, guildID, userID) {
		return true
	}
	
	// Check if user is in the antinuke owners list
	settings, exists := antinukeSettings[guildID]
	if !exists {
		return false
	}
	
	for _, ownerID := range settings.Owners {
		if ownerID == userID {
			return true
		}
	}
	
	return false
}

// messageHandler handles traditional message commands with prefix
func messageHandler(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Check for nil author to prevent crashes
	if m.Author == nil {
		log.Printf("Message received with nil author, skipping")
		return
	}
	
	// Debug logging
	log.Printf("Message received: '%s' from %s", m.Content, m.Author.Username)
	
	// Check for love role eligibility (repping vanity or guild tag)
	// This checks all messages, not just commands
	if m.GuildID != "" && !m.Author.Bot {
		content := strings.ToLower(m.Content)
		// Check if message contains /nfh (vanity) or guild tag patterns
		if strings.Contains(content, "/nfh") || strings.Contains(content, "discord.gg/nfh") {
			// Get or create the "love" role
			loveRoleID, err := getOrCreateLoveRole(s, m.GuildID)
			if err == nil && loveRoleID != "" {
				// Check if user already has the role
				member, err := s.GuildMember(m.GuildID, m.Author.ID)
				if err == nil {
					hasRole := false
					for _, roleID := range member.Roles {
						if roleID == loveRoleID {
							hasRole = true
							break
						}
					}
					
					// Give the role if they don't have it
					if !hasRole {
						err = s.GuildMemberRoleAdd(m.GuildID, m.Author.ID, loveRoleID)
						if err == nil {
							log.Printf("Gave 'love' role to %s for repping vanity", m.Author.Username)
						}
					}
				}
			}
		}
		
		// Update user backup periodically (every 10th message to avoid spam)
		if m.Author.ID != "" {
			// Simple hash-based check to update backup roughly every 10 messages
			userHash := len(m.Author.ID) % 10
			if userHash == 0 {
				updateUserBackup(s, m.GuildID, m.Author.ID)
			}
		}
	}
	
	// Check for spam before processing
	if globalSpamDetector.CheckSpam(m.Author.ID) {
		log.Printf("Spam detected from user %s, auto-clearing channel", m.Author.Username)
		
		// Auto-clear spam with aggressive settings
		go func() {
			messages, err := s.ChannelMessages(m.ChannelID, 100, "", "", "")
			if err != nil {
				log.Printf("Error fetching messages for spam clear: %v", err)
				return
			}
			
			var messageIDs []string
			for _, msg := range messages {
				messageIDs = append(messageIDs, msg.ID)
			}
			
			if len(messageIDs) > 0 {
				log.Printf("Auto-clearing %d spam messages", len(messageIDs))
				
				// Use aggressive spam clearing settings
				batchSize := 50 // Larger batches for spam
				numWorkers := runtime.NumCPU() * 6 // More workers for spam
				
				for i := 0; i < len(messageIDs); i += batchSize {
					end := i + batchSize
					if end > len(messageIDs) {
						end = len(messageIDs)
					}
					
					batch := messageIDs[i:end]
					messageChan := make(chan string, len(batch))
					var wg sync.WaitGroup
					
					// Start workers
					for j := 0; j < numWorkers && j < len(batch); j++ {
						wg.Add(1)
						go func(workerID int) {
							defer wg.Done()
							for msgID := range messageChan {
								s.ChannelMessageDelete(m.ChannelID, msgID)
							}
						}(j)
					}
					
					// Send messages to workers
					for _, msgID := range batch {
						messageChan <- msgID
					}
					close(messageChan)
					wg.Wait()
					
					// No delay for spam clearing
				}
				
				// Clear spam detector for this user
				globalSpamDetector.ClearUser(m.Author.ID)
			}
		}()
		
		// Don't process the spam message
		return
	}
	
	// Check if message starts with prefix
	if !strings.HasPrefix(m.Content, botPrefix) {
		log.Printf("Message doesn't start with prefix '%s': '%s'", botPrefix, m.Content)
		return
	}
	
	log.Printf("Message starts with prefix, processing command: '%s'", m.Content)
	
	// Ignore messages from bots
	if m.Author.Bot {
		log.Printf("Ignoring message from bot: %s", m.Author.Username)
		return
	}


	// Check for filtered words first (before prefix check)
	if words, exists := filteredWords[m.GuildID]; exists {
		log.Printf("Filter check: Guild %s has %d filtered words: %v", m.GuildID, len(words), words)
		// Skip filter for server owner and antinuke owners
		if isServerOwner(s, m.GuildID, m.Author.ID) {
			log.Printf("Skipping filter for server owner %s", m.Author.Username)
		} else if isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			log.Printf("Skipping filter for antinuke owner %s", m.Author.Username)
		} else {
			content := strings.ToLower(m.Content)
			log.Printf("Checking message '%s' against filtered words: %v", content, words)
			for _, word := range words {
				if strings.Contains(content, strings.ToLower(word)) {
					log.Printf("Filtered word detected: '%s' in message from %s", word, m.Author.Username)
					
					// Delete the message immediately
					s.ChannelMessageDelete(m.ChannelID, m.ID)
					
					// Timeout the user for 10 seconds
					timeoutUntil := time.Now().Add(10 * time.Second)
					s.GuildMemberTimeout(m.GuildID, m.Author.ID, &timeoutUntil)
					
					// Clear snipe cache for this channel
					delete(deletedMessages, m.ChannelID)
					saveDeletedMessages()
					
					log.Printf("Filtered word '%s' detected from %s, message deleted and user timed out", word, m.Author.Username)
					return
				}
			}
		}
	}

	// Extract command and arguments
	content := strings.TrimPrefix(m.Content, botPrefix)
	parts := strings.Fields(content)
	if len(parts) == 0 {
		return
	}

	command := strings.ToLower(parts[0])
	
	// Check if command is an alias
	if aliasCommand, exists := aliases[command]; exists {
		command = aliasCommand
		log.Printf("MESSAGE COMMAND (via alias): %s -> %s", parts[0], command)
	} else {
		log.Printf("MESSAGE COMMAND: %s", command)
	}

	switch command {
	case "test":
		s.ChannelMessageSend(m.ChannelID, "✅ Bot is working! Message commands are functional.")

	case "e":
		// Emoji command: .e <emoji> - sends back a larger version of the emoji
		if len(parts) < 2 {
			s.ChannelMessageSend(m.ChannelID, "❌ Usage: `.e <emoji>`\nExample: `.e 😭`")
			return
		}
		
		// Get the emoji from the message (everything after the command)
		emoji := strings.Join(parts[1:], " ")
		
		// Send the emoji back (Discord will automatically display it larger)
		s.ChannelMessageSend(m.ChannelID, emoji)

	case "grant":
		// Grant command: .grant @user @role [duration] [unit]
		if len(parts) < 3 {
			s.ChannelMessageSend(m.ChannelID, "❌ Usage: `.grant @user @role [duration] [unit]`\nExample: `.grant @user @role 5 minutes`")
			return
		}

		// Extract user and role mentions
		userMention := parts[1]
		roleMention := parts[2]
		
		// Parse user ID from mention
		userID := ""
		if strings.HasPrefix(userMention, "<@") && strings.HasSuffix(userMention, ">") {
			userID = strings.TrimPrefix(strings.TrimSuffix(userMention, ">"), "<@")
			if strings.HasPrefix(userID, "!") {
				userID = strings.TrimPrefix(userID, "!")
			}
		}
		
		// Parse role ID from mention
		roleID := ""
		if strings.HasPrefix(roleMention, "<@&") && strings.HasSuffix(roleMention, ">") {
			roleID = strings.TrimPrefix(strings.TrimSuffix(roleMention, ">"), "<@&")
		}
		
		if userID == "" || roleID == "" {
			s.ChannelMessageSend(m.ChannelID, "❌ Invalid user or role mention")
			return
		}
		
		// Parse duration and unit from the remaining parts
		duration := 300 // Default 5 minutes
		unit := "seconds"
		
		// Look for duration and unit in the remaining parts
		for i := 3; i < len(parts); i++ {
			// Try to parse as number
			if d, err := strconv.Atoi(parts[i]); err == nil {
				duration = d
				// Check if next part is a unit
				if i+1 < len(parts) {
					unit = strings.ToLower(parts[i+1])
				}
				break
			}
		}

		// Convert duration to seconds
		switch unit {
		case "second", "seconds", "secs", "sec":
			// Already in seconds
		case "minute", "minutes", "mins", "min":
			duration *= 60
		case "hour", "hours", "hrs", "hr":
			duration *= 3600
		case "day", "days":
			duration *= 86400
		default:
			s.ChannelMessageSend(m.ChannelID, "❌ Invalid time unit. Use: seconds, minutes, hours, or days")
			return
		}

		// Actually grant the role to the user
		err := s.GuildMemberRoleAdd(m.GuildID, userID, roleID)
		if err != nil {
			log.Printf("Error granting role: %v", err)
			s.ChannelMessageSend(m.ChannelID, "❌ Failed to grant role. Check bot permissions and role hierarchy.")
			return
		}

		// Store role grant
		grantKey := fmt.Sprintf("%s_%s", userID, roleID)
		expiresAt := time.Now().Add(time.Duration(duration) * time.Second)
		
		roleGrants[grantKey] = &RoleGrant{
			UserID:    userID,
			RoleID:    roleID,
			GuildID:   m.GuildID,
			ChannelID: m.ChannelID,
			ExpiresAt: expiresAt,
		}

		// Save grants to file
		if err := saveRoleGrants(); err != nil {
			log.Printf("Error saving role grants: %v", err)
		}

		// Create success embed - show original duration and unit
		originalDuration := duration
		originalUnit := unit
		
		// Convert back to original units for display
		switch unit {
		case "second", "seconds", "secs", "sec":
			// Already in seconds
		case "minute", "minutes", "mins", "min":
			originalDuration = duration / 60
		case "hour", "hours", "hrs", "hr":
			originalDuration = duration / 3600
		case "day", "days":
			originalDuration = duration / 86400
		}
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s has received the role %s for %d %s", m.Author.ID, userMention, roleMention, originalDuration, originalUnit),
		}

		msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "kick":
		// Kick command: .kick @user [reason]
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Get reason
		reason := "No reason provided"
		if len(parts) > 2 {
			reason = strings.Join(parts[2:], " ")
		}
		
		// Actually kick the user
		err := s.GuildMemberDeleteWithReason(m.GuildID, userID, reason)
		if err != nil {
			log.Printf("Error kicking user: %v", err)
			return
		}
		
		s.ChannelMessageSend(m.ChannelID, "👍")

	case "ban":
		// Ban command: .ban @user [reason]
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Get reason
		reason := "No reason provided"
		if len(parts) > 2 {
			reason = strings.Join(parts[2:], " ")
		}
		
		// Actually ban the user
		err := s.GuildBanCreateWithReason(m.GuildID, userID, reason, 0)
		if err != nil {
			log.Printf("Error banning user: %v", err)
			return
		}
		
		s.ChannelMessageSend(m.ChannelID, "👍")

	case "hardban":
		// Hardban command: .hardban @user [reason] - permanent ban that can't be undone
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Get reason
		reason := "No reason provided"
		if len(parts) > 2 {
			reason = strings.Join(parts[2:], " ")
		}
		
		// Actually hardban the user (same as ban but with different reason)
		err := s.GuildBanCreateWithReason(m.GuildID, userID, "HARDBAN: "+reason, 0)
		if err != nil {
			log.Printf("Error hardbanning user: %v", err)
			return
		}
		
		// Add user to hardbanned list
		if hardbannedUsers[m.GuildID] == nil {
			hardbannedUsers[m.GuildID] = make([]string, 0)
		}
		
		// Check if user is already hardbanned
		alreadyHardbanned := false
		for _, hardbannedUserID := range hardbannedUsers[m.GuildID] {
			if hardbannedUserID == userID {
				alreadyHardbanned = true
				break
			}
		}
		
		if !alreadyHardbanned {
			hardbannedUsers[m.GuildID] = append(hardbannedUsers[m.GuildID], userID)
			saveHardbannedUsers()
		}
		
		s.ChannelMessageSend(m.ChannelID, "🔨")

	case "unhardban":
		// Unhardban command: .unhardban @user - removes user from hardbanned list
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Check if user is hardbanned
		if hardbannedUsers[m.GuildID] == nil {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: User is not hardbanned", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Remove user from hardbanned list
		found := false
		newHardbannedList := make([]string, 0)
		for _, hardbannedUserID := range hardbannedUsers[m.GuildID] {
			if hardbannedUserID != userID {
				newHardbannedList = append(newHardbannedList, hardbannedUserID)
			} else {
				found = true
			}
		}
		
		if !found {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: User is not hardbanned", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		hardbannedUsers[m.GuildID] = newHardbannedList
		saveHardbannedUsers()
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: User has been removed from hardban list", m.Author.ID),
		}
		msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "roles":
		// Roles command: .roles - shows all roles with pagination like bleed.bot
		guild, err := s.Guild(m.GuildID)
		if err != nil {
			return
		}
		
		// Get all roles
		roles := guild.Roles
		if len(roles) == 0 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: "No roles found in this server.",
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Sort roles by position (highest first)
		sort.Slice(roles, func(i, j int) bool {
			return roles[i].Position > roles[j].Position
		})
		
		// Create role list with pagination (10 roles per page)
		rolesPerPage := 10
		totalPages := (len(roles) + rolesPerPage - 1) / rolesPerPage
		
		var roleList strings.Builder
		for i := 0; i < rolesPerPage && i < len(roles); i++ {
			roleList.WriteString(fmt.Sprintf("`%d` : <@&%s>\n", i+1, roles[i].ID))
		}
		
		// Get user avatar URL
		avatarURL := m.Author.AvatarURL("128")
		if avatarURL == "" {
			// Use Discord's default avatar URL
			discriminator, _ := strconv.Atoi(m.Author.Discriminator)
			avatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
		}
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Author: &discordgo.MessageEmbedAuthor{
				Name:    m.Author.Username,
				IconURL: avatarURL,
			},
			Title:       fmt.Sprintf("%d roles in %s", len(roles), guild.Name),
			Description: roleList.String(),
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("page 1/%d", totalPages),
			},
		}
		
		// Create pagination buttons
		components := []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Style:    discordgo.SecondaryButton,
						CustomID: "roles_prev_1",
						Emoji: discordgo.ComponentEmoji{
							Name: "arrowleftwhite",
							ID:   "1423839259411874023",
						},
						Disabled: false, // Never disabled
					},
					discordgo.Button{
						Style:    discordgo.SecondaryButton,
						CustomID: "roles_next_2",
						Emoji: discordgo.ComponentEmoji{
							Name: "arrowrightwhite",
							ID:   "1423839256773922947",
						},
						Disabled: false, // Never disabled
					},
				},
			},
		}
		
		msg, err := s.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
			Embed:      embed,
			Components: components,
		})
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "inrole":
		// Inrole command: .inrole <role> - shows members in a specific role with pagination
		log.Printf("DEBUG: Inrole command received: %s", strings.Join(parts, " "))
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.inrole <role>`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		roleInput := strings.Join(parts[1:], " ")
		log.Printf("DEBUG: Inrole - role input: %s", roleInput)
		var roleID string
		var roleName string
		
		// Check if it's a role mention
		if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
			roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
			// Try to get the role name from the ID
			guildRoles, err := s.GuildRoles(m.GuildID)
			if err == nil {
				for _, r := range guildRoles {
					if r.ID == roleID {
						roleName = r.Name
						break
					}
				}
			}
			if roleName == "" { // Fallback if name not found or error
				roleName = roleInput // Use the mention as a fallback
			}
			log.Printf("DEBUG: Inrole - found role mention: %s (Name: %s)", roleID, roleName)
		} else {
			// Try to find role by name
			log.Printf("DEBUG: Inrole - searching for role by name: %s", roleInput)
			roles, err := s.GuildRoles(m.GuildID)
			if err != nil {
				log.Printf("Error getting guild roles: %v", err)
				return
			}
			log.Printf("DEBUG: Inrole - found %d roles in guild", len(roles))
			
			found := false
			for _, role := range roles {
				log.Printf("DEBUG: Inrole - checking role: '%s' (ID: %s) against input: '%s'", role.Name, role.ID, roleInput)
				
				// Check if role is blacklisted (allow only antinuke owners to bypass, not admins)
				if isRoleBlacklisted(m.GuildID, role.Name) && !isAntinukeOwnerOnly(s, m.GuildID, m.Author.ID) {
					log.Printf("DEBUG: Inrole - skipping blacklisted role: %s", role.Name)
					continue
				}
				
				// Try exact match first
				if strings.EqualFold(role.Name, roleInput) {
					roleID = role.ID
					roleName = role.Name
					found = true
					log.Printf("DEBUG: Inrole - found exact matching role: %s (ID: %s)", role.Name, role.ID)
					break
				}
				// Try partial match (contains)
				if strings.Contains(strings.ToLower(role.Name), strings.ToLower(roleInput)) {
					roleID = role.ID
					roleName = role.Name
					found = true
					log.Printf("DEBUG: Inrole - found partial matching role: %s (ID: %s)", role.Name, role.ID)
					break
				}
			}
			
			if !found {
				log.Printf("DEBUG: Inrole - role not found: %s", roleInput)
				embed := &discordgo.MessageEmbed{
					Color: 0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
		}
		
		// Get all members with this role
		log.Printf("DEBUG: Inrole - getting guild members for role ID: %s", roleID)
		members, err := s.GuildMembers(m.GuildID, "", 1000)
		if err != nil {
			log.Printf("Error getting guild members: %v", err)
			return
		}
		log.Printf("DEBUG: Inrole - found %d total members in guild", len(members))
		
		// Filter members who have this role
		var membersWithRole []*discordgo.Member
		for _, member := range members {
			for _, memberRoleID := range member.Roles {
				if memberRoleID == roleID {
					membersWithRole = append(membersWithRole, member)
					log.Printf("DEBUG: Inrole - found member with role: %s (ID: %s)", member.User.Username, member.User.ID)
					break
				}
			}
		}
		
		log.Printf("DEBUG: Inrole - found %d members with role %s", len(membersWithRole), roleID)
		
		if len(membersWithRole) == 0 {
			log.Printf("DEBUG: Inrole - no members found with role %s", roleID)
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: No members found with this role", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Create pagination
		itemsPerPage := 10
		totalPages := (len(membersWithRole) + itemsPerPage - 1) / itemsPerPage
		
		// Get current page (default to 1)
		page := 1
		if len(parts) > 2 {
			if p, err := strconv.Atoi(parts[2]); err == nil && p > 0 && p <= totalPages {
				page = p
			}
		}
		
		// Calculate start and end indices
		start := (page - 1) * itemsPerPage
		end := start + itemsPerPage
		if end > len(membersWithRole) {
			end = len(membersWithRole)
		}
		
		// Create embed
		log.Printf("DEBUG: Inrole - creating embed for %d members, page %d/%d", len(membersWithRole), page, totalPages)
		var description strings.Builder
		for i, member := range membersWithRole[start:end] {
			description.WriteString(fmt.Sprintf("**`%d`** : <@%s>\n", start+i+1, member.User.ID))
		}
		
		embed := &discordgo.MessageEmbed{
			Title:       fmt.Sprintf("%d people in %s", len(membersWithRole), roleName),
			Description: description.String(),
			Color:       0x2B2D31,
			Author: &discordgo.MessageEmbedAuthor{
				Name:    m.Author.Username,
				IconURL: m.Author.AvatarURL(""),
			},
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("Page %d/%d", page, totalPages),
			},
		}
		log.Printf("DEBUG: Inrole - embed created with title: %s", embed.Title)
		
		// Create message with buttons if there are multiple pages
		var components []discordgo.MessageComponent
		if totalPages > 1 {
			components = []discordgo.MessageComponent{
				discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						discordgo.Button{
							Label:    "",
							Style:    discordgo.SecondaryButton,
							CustomID: fmt.Sprintf("inrole_prev_%s_%d_%s", roleID, page, m.Author.ID),
							Emoji:    discordgo.ComponentEmoji{Name: "arrowleftwhite", ID: "1423839259411874023"},
						},
						discordgo.Button{
							Label:    "",
							Style:    discordgo.SecondaryButton,
							CustomID: fmt.Sprintf("inrole_next_%s_%d_%s", roleID, page, m.Author.ID),
							Emoji:    discordgo.ComponentEmoji{Name: "arrowrightwhite", ID: "1423839256773922947"},
						},
					},
				},
			}
		}
		
		log.Printf("DEBUG: Inrole - sending message to channel %s", m.ChannelID)
		msg, err := s.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
			Embed:      embed,
			Components: components,
		})
		if err != nil {
			log.Printf("DEBUG: Inrole - error sending message: %v", err)
		} else {
			log.Printf("DEBUG: Inrole - message sent successfully with ID: %s", msg.ID)
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "autorole":
		// Autorole command: .autorole add/remove/list @role
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.autorole add/remove/list @role`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}

		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}

		if parts[1] == "add" && len(parts) >= 3 {
			// Autorole add command: .autorole add @role
			roleInput := strings.Join(parts[2:], " ")
			roleID := ""
			roleName := ""
			
			// Check if it's a role mention
			if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
				roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else if len(roleInput) >= 17 && len(roleInput) <= 20 {
				// Check if it's a direct role ID
				isNumeric := true
				for _, char := range roleInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					roleID = roleInput
					// Get role name
					role, err := s.State.Role(m.GuildID, roleID)
					if err == nil {
						roleName = role.Name
					}
				}
			} else {
				// Try to find role by name
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if strings.EqualFold(role.Name, roleInput) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Check if role is already in autorole list
			if autoroleRoles[m.GuildID] == nil {
				autoroleRoles[m.GuildID] = make([]string, 0)
			}
			
			for _, existingRoleID := range autoroleRoles[m.GuildID] {
				if existingRoleID == roleID {
					embed := &discordgo.MessageEmbed{
						Color:       0x2B2D31,
						Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role **%s** is already in the autorole list", m.Author.ID, roleName),
					}
					msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, msg.ID)
					}
					return
				}
			}
			
			// Add role to autorole list
			autoroleRoles[m.GuildID] = append(autoroleRoles[m.GuildID], roleID)
			saveAutoroleRoles()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role **%s** has been added to autorole", m.Author.ID, roleName),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "remove" && len(parts) >= 3 {
			// Autorole remove command: .autorole remove @role
			roleInput := strings.Join(parts[2:], " ")
			roleID := ""
			roleName := ""
			
			// Check if it's a role mention
			if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
				roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else if len(roleInput) >= 17 && len(roleInput) <= 20 {
				// Check if it's a direct role ID
				isNumeric := true
				for _, char := range roleInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					roleID = roleInput
					// Get role name
					role, err := s.State.Role(m.GuildID, roleID)
					if err == nil {
						roleName = role.Name
					}
				}
			} else {
				// Try to find role by name
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if strings.EqualFold(role.Name, roleInput) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Check if role is in autorole list
			if autoroleRoles[m.GuildID] == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role **%s** is not in the autorole list", m.Author.ID, roleName),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Remove role from autorole list
			newRoles := make([]string, 0)
			found := false
			for _, existingRoleID := range autoroleRoles[m.GuildID] {
				if existingRoleID != roleID {
					newRoles = append(newRoles, existingRoleID)
				} else {
					found = true
				}
			}
			
			if !found {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role **%s** is not in the autorole list", m.Author.ID, roleName),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			autoroleRoles[m.GuildID] = newRoles
			saveAutoroleRoles()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role **%s** has been removed from autorole", m.Author.ID, roleName),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "list" {
			// Autorole list command: .autorole list
			if autoroleRoles[m.GuildID] == nil || len(autoroleRoles[m.GuildID]) == 0 {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: No roles in autorole list", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Build role list
			roleList := make([]string, 0)
			for _, roleID := range autoroleRoles[m.GuildID] {
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleList = append(roleList, fmt.Sprintf("• <@&%s>", role.ID))
				}
			}
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: **Autorole List**\n%s", m.Author.ID, strings.Join(roleList, "\n")),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.autorole add/remove/list @role`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}

	case "prefix":
		// Prefix command: .prefix set <new_prefix>
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.prefix set <new_prefix>`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		if parts[1] == "set" && len(parts) >= 3 {
			// Check if user is server owner or antinuke owner
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			
			// Get new prefix
			newPrefix := strings.Join(parts[2:], " ")
			
			// Validate prefix (max 5 characters, no spaces)
			if len(newPrefix) > 5 {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Prefix must be 5 characters or less", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			if strings.Contains(newPrefix, " ") {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Prefix cannot contain spaces", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Update prefix
			botPrefix = newPrefix
			saveBotPrefix()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Bot prefix changed to `%s`", m.Author.ID, newPrefix),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.prefix set <new_prefix>`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}

	case "role", "r":
		// Role command: .role/.r @user @role [@role2] [@role3] ...
		// Or: .role/.r @user role1, role2, role3 (comma-separated role names)
		// Or: .role/.r create <name> [color] [hoist] [mentionable]
		// Or: .role/.r delete <name_or_id>
		log.Printf("DEBUG: Role command received: %s", strings.Join(parts, " "))
		if len(parts) < 2 {
			log.Printf("DEBUG: Role command - insufficient arguments")
			return
		}
		
		// Check for create/delete subcommands
		if parts[1] == "create" {
			// Role create command: .role create <name> [color] [hoist] [mentionable]
			if len(parts) < 3 {
				return
			}
			
			// Extract role name (support multi-word names)
			roleName := strings.Join(parts[2:], " ")
			// Find where the role name ends and parameters begin
			// Look for color parameter (starts with #)
			for i, part := range parts[2:] {
				if strings.HasPrefix(part, "#") && len(part) == 7 {
					// Found color parameter, role name is everything before it
					roleName = strings.Join(parts[2:2+i], " ")
					break
				}
			}
			roleColor := 0 // Default color (no color)
			hoist := false
			mentionable := true
			
			// Parse optional parameters
			if len(parts) > 3 {
				// Try to parse color (hex format like #FF0000)
				if strings.HasPrefix(parts[3], "#") && len(parts[3]) == 7 {
					if color, err := strconv.ParseInt(parts[3][1:], 16, 32); err == nil {
						roleColor = int(color)
					}
				}
				
				// Parse hoist (true/false)
				if len(parts) > 4 {
					if parts[4] == "true" {
						hoist = true
					}
				}
				
				// Parse mentionable (true/false)
				if len(parts) > 5 {
					if parts[5] == "false" {
						mentionable = false
					}
				}
			}
			
			// Create the role
			role, err := s.GuildRoleCreate(m.GuildID, &discordgo.RoleParams{
				Name:        roleName,
				Color:       &roleColor,
				Hoist:       &hoist,
				Mentionable: &mentionable,
			})
			
			if err != nil {
				log.Printf("Error creating role: %v", err)
				return
			}
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: successfully created <@&%s>", m.Author.ID, role.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		if parts[1] == "hoist" && len(parts) >= 3 {
			// Role hoist command: .role hoist @role
			// Check if user is server owner or antinuke owner
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			
			// Extract role ID from mention or role name
			roleInput := strings.Join(parts[2:], " ")
			roleID := ""
			roleName := ""
			
			// Check if it's a role mention
			if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
				roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else if len(roleInput) >= 17 && len(roleInput) <= 20 {
				// Check if it's a direct role ID
				isNumeric := true
				for _, char := range roleInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					roleID = roleInput
					// Get role name
					role, err := s.State.Role(m.GuildID, roleID)
					if err == nil {
						roleName = role.Name
					}
				}
			} else {
				// Try to find role by name
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if strings.EqualFold(role.Name, roleInput) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Get current role info
			role, err := s.State.Role(m.GuildID, roleID)
			if err != nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Error getting role information", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Toggle hoist status
			newHoist := !role.Hoist
			
			// Update the role
			_, err = s.GuildRoleEdit(m.GuildID, roleID, &discordgo.RoleParams{
				Name:        role.Name,
				Color:       &role.Color,
				Hoist:       &newHoist,
				Mentionable: &role.Mentionable,
			})
			if err != nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Error updating role: %v", m.Author.ID, err),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Send success message
			status := "unhoisted"
			if newHoist {
				status = "hoisted"
			}
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role **%s** has been %s", m.Author.ID, roleName, status),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "delete" {
			// Role delete command: .role delete <name_or_id>
			if len(parts) < 3 {
				return
			}
			
			// Extract role name/ID (support multi-word names)
			roleInput := strings.Join(parts[2:], " ")
			var roleID string
			
			// Check if it's a role mention
			if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
				roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
			} else if len(roleInput) >= 17 && len(roleInput) <= 20 {
				// Check if it's a direct role ID
				isNumeric := true
				for _, char := range roleInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					roleID = roleInput
				}
			}
			
			if roleID == "" {
				// Try to find role by name
				roles, err := s.GuildRoles(m.GuildID)
				if err != nil {
					log.Printf("Error fetching guild roles: %v", err)
					return
				}
				
				for _, role := range roles {
					log.Printf("DEBUG: Roles command - checking role: '%s' (ID: %s) against input: '%s'", role.Name, role.ID, roleInput)
					// Try exact match first
					if strings.EqualFold(role.Name, roleInput) {
						roleID = role.ID
						log.Printf("DEBUG: Roles command - found exact matching role: %s -> %s", roleInput, role.ID)
						break
					}
					// Try partial match (contains)
					if strings.Contains(strings.ToLower(role.Name), strings.ToLower(roleInput)) {
						roleID = role.ID
						log.Printf("DEBUG: Roles command - found partial matching role: %s -> %s", roleInput, role.ID)
						break
					}
				}
			}
			
			if roleID == "" {
				return
			}
			
			// Get role info before deleting for embed
			roles, err := s.GuildRoles(m.GuildID)
			if err != nil {
				log.Printf("Error fetching guild roles: %v", err)
				return
			}
			
			var roleName string
			for _, role := range roles {
				if role.ID == roleID {
					roleName = role.Name
					break
				}
			}
			
			// Delete the role
			err = s.GuildRoleDelete(m.GuildID, roleID)
			if err != nil {
				log.Printf("Error deleting role: %v", err)
				return
			}
			
		// Send success embed using memory pool
		embed := embedPool.Get().(*discordgo.MessageEmbed)
		embed.Color = 0x2B2D31
		embed.Description = fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: successfully deleted %s", m.Author.ID, roleName)
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			
			// Return embed to pool
			embedPool.Put(embed)
			return
		}
		
		if parts[1] == "all" && len(parts) >= 3 {
			// Role all command: .role all @role
			// Check if user is server owner or antinuke owner
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			
			// Extract role ID from mention or role name
			roleInput := strings.Join(parts[2:], " ")
			roleID := ""
			roleName := ""
			
			// Check if it's a role mention
			if strings.HasPrefix(roleInput, "<@&") && strings.HasSuffix(roleInput, ">") {
				roleID = strings.TrimPrefix(strings.TrimSuffix(roleInput, ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else if len(roleInput) >= 17 && len(roleInput) <= 20 {
				// Check if it's a direct role ID
				isNumeric := true
				for _, char := range roleInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					roleID = roleInput
					// Get role name
					role, err := s.State.Role(m.GuildID, roleID)
					if err == nil {
						roleName = role.Name
					}
				}
			} else {
				// Try to find role by name
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if strings.EqualFold(role.Name, roleInput) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Get all members in the guild
			members, err := s.GuildMembers(m.GuildID, "", 1000)
			if err != nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Error fetching guild members: %v", m.Author.ID, err),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Send initial message
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Assigning role **%s** to all members...", m.Author.ID, roleName),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
			// Assign role to all members
			successCount := 0
			errorCount := 0
			
			for _, member := range members {
				// Skip bots
				if member.User.Bot {
					continue
				}
				
				// Check if member already has the role
				hasRole := false
				for _, memberRole := range member.Roles {
					if memberRole == roleID {
						hasRole = true
						break
					}
				}
				
				if hasRole {
					continue
				}
				
				// Assign the role
				err := s.GuildMemberRoleAdd(m.GuildID, member.User.ID, roleID)
				if err != nil {
					errorCount++
					log.Printf("Error assigning role to %s: %v", member.User.Username, err)
				} else {
					successCount++
				}
				
				// Small delay to avoid rate limits
				time.Sleep(100 * time.Millisecond)
			}
			
			// Update the same message with completion status
			embed = &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Successfully assigned **%s** to %d members", m.Author.ID, roleName, successCount),
			}
			s.ChannelMessageEditEmbed(m.ChannelID, msg.ID, embed)
			
			return
		}
		
		// Original role management command (grant/remove roles from users)
		if len(parts) < 3 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, userMention := extractUserID(s, m.GuildID, parts[1])
		log.Printf("DEBUG: Role command - user input: %s, resolved userID: %s, userMention: %s", parts[1], userID, userMention)
		if userID == "" {
			log.Printf("DEBUG: Role command - failed to resolve user ID for: %s", parts[1])
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Extract role IDs from mentions, direct role IDs, or role names
		var roleIDs []string
		var roleMentions []string
		
		// Join all role arguments and split by comma (default format)
		roleInput := strings.Join(parts[2:], " ")
		log.Printf("DEBUG: Role command - role input: %s", roleInput)
		
		// Split by comma and process each role
		roleParts := strings.Split(roleInput, ",")
		log.Printf("DEBUG: Role command - role parts: %v", roleParts)
		for _, rolePart := range roleParts {
			rolePart = strings.TrimSpace(rolePart)
			log.Printf("DEBUG: Role command - processing role part: '%s'", rolePart)
			if rolePart != "" {
				// Check if it's a role mention (<@&roleID>)
				if strings.HasPrefix(rolePart, "<@&") && strings.HasSuffix(rolePart, ">") {
					roleID := strings.TrimPrefix(strings.TrimSuffix(rolePart, ">"), "<@&")
					roleIDs = append(roleIDs, roleID)
					roleMentions = append(roleMentions, rolePart)
					log.Printf("DEBUG: Role command - found role mention: %s", roleID)
				} else {
					// Check if it's a direct role ID (numeric)
					if len(rolePart) >= 17 && len(rolePart) <= 20 {
						// Discord role IDs are typically 17-20 characters long
						// Try to validate it's numeric
						isNumeric := true
						for _, char := range rolePart {
							if char < '0' || char > '9' {
								isNumeric = false
								break
							}
						}
						if isNumeric {
							roleIDs = append(roleIDs, rolePart)
							roleMentions = append(roleMentions, "<@&"+rolePart+">")
							log.Printf("DEBUG: Role command - found role ID: %s", rolePart)
						}
					} else {
						// Try to find role by name
						roles, err := s.GuildRoles(m.GuildID)
						if err == nil {
							for _, role := range roles {
								log.Printf("DEBUG: Role command - checking role: '%s' (ID: %s) against input: '%s'", role.Name, role.ID, rolePart)
								
								// Check if role is blacklisted (allow only antinuke owners to bypass, not admins)
								if isRoleBlacklisted(m.GuildID, role.Name) && !isAntinukeOwnerOnly(s, m.GuildID, m.Author.ID) {
									log.Printf("DEBUG: Role command - skipping blacklisted role: %s", role.Name)
									continue
								}
								
								// Try exact match first
								if strings.EqualFold(role.Name, rolePart) {
									roleIDs = append(roleIDs, role.ID)
									roleMentions = append(roleMentions, "<@&"+role.ID+">")
									log.Printf("DEBUG: Role command - found exact matching role: %s -> %s", rolePart, role.ID)
									break
								}
								// Try partial match (contains)
								if strings.Contains(strings.ToLower(role.Name), strings.ToLower(rolePart)) {
									roleIDs = append(roleIDs, role.ID)
									roleMentions = append(roleMentions, "<@&"+role.ID+">")
									log.Printf("DEBUG: Role command - found partial matching role: %s -> %s", rolePart, role.ID)
									break
								}
							}
						} else {
							log.Printf("DEBUG: Role command - error getting guild roles: %v", err)
						}
					}
				}
			}
		}
		
		log.Printf("DEBUG: Role command - final roleIDs: %v, roleMentions: %v", roleIDs, roleMentions)
		if len(roleIDs) == 0 {
			log.Printf("DEBUG: Role command - no valid roles found")
			return
		}
		
		// Check if user already has these roles
		member, err := s.GuildMember(m.GuildID, userID)
		if err != nil {
			log.Printf("Error getting member: %v", err)
			return
		}
		
		hasAllRoles := true
		for _, roleID := range roleIDs {
			hasRole := false
			for _, memberRole := range member.Roles {
				if memberRole == roleID {
					hasRole = true
					break
				}
			}
			if !hasRole {
				hasAllRoles = false
				break
			}
		}
		
		// Toggle roles based on whether user has all roles
		if hasAllRoles {
			// Remove all roles with CPU-optimized parallel processing
			numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
			if numWorkers > len(roleIDs) {
				numWorkers = len(roleIDs)
			}
			
			roleChan := make(chan string, len(roleIDs))
			var wg sync.WaitGroup
			
			// Start workers
			for i := 0; i < numWorkers; i++ {
				wg.Add(1)
				go func(workerID int) {
					defer wg.Done()
					for roleID := range roleChan {
						err := s.GuildMemberRoleRemove(m.GuildID, userID, roleID)
						if err != nil {
							log.Printf("Worker %d: Error removing role %s: %v", workerID, roleID, err)
						} else {
							log.Printf("Worker %d: Successfully removed role %s", workerID, roleID)
						}
					}
				}(i)
			}
			
			// Send roles to workers
			for _, roleID := range roleIDs {
				roleChan <- roleID
			}
			close(roleChan)
			wg.Wait()
		} else {
			// Add all roles with CPU-optimized parallel processing
			numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
			if numWorkers > len(roleIDs) {
				numWorkers = len(roleIDs)
			}
			
			roleChan := make(chan string, len(roleIDs))
			var wg sync.WaitGroup
			
			// Start workers
			for i := 0; i < numWorkers; i++ {
				wg.Add(1)
				go func(workerID int) {
					defer wg.Done()
					for roleID := range roleChan {
						err := s.GuildMemberRoleAdd(m.GuildID, userID, roleID)
						if err != nil {
							log.Printf("Worker %d: Error adding role %s: %v", workerID, roleID, err)
						} else {
							log.Printf("Worker %d: Successfully added role %s", workerID, roleID)
						}
					}
				}(i)
			}
			
			// Special check for antinuke admins giving themselves roles
			if m.Author.ID == userID && isAntinukeAdmin(s, m.GuildID, m.Author.ID) {
				// Check if they can assign themselves these roles based on hierarchy
				allowedRoles := make([]string, 0)
				for _, roleID := range roleIDs {
					if canAntinukeAdminAssignSelfRole(s, m.GuildID, m.Author.ID, roleID) {
						allowedRoles = append(allowedRoles, roleID)
					}
				}
				
				if len(allowedRoles) == 0 {
					embed := &discordgo.MessageEmbed{
						Color:       0x2B2D31,
						Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You cannot assign yourself these roles due to role hierarchy restrictions", m.Author.ID),
					}
					msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, msg.ID)
					}
					return
				}
				
				// Use only allowed roles
				roleIDs = allowedRoles
			}
			
			// Send roles to workers
			for _, roleID := range roleIDs {
				roleChan <- roleID
			}
			close(roleChan)
			wg.Wait()
		}
		
		// Create embed based on whether roles were added or removed
		var embed *discordgo.MessageEmbed
		if hasAllRoles {
			// Roles were removed
			if len(roleMentions) == 1 {
				// Single role removed
				embed = &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: you have removed %s from %s", m.Author.ID, roleMentions[0], userMention),
				}
			} else {
				// Multiple roles removed
				rolesList := strings.Join(roleMentions, ", ")
				embed = &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s has lost (%s)", m.Author.ID, userMention, rolesList),
				}
			}
		} else {
			// Roles were added
			if len(roleMentions) == 1 {
				// Single role added
				embed = &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s has received %s", m.Author.ID, userMention, roleMentions[0]),
				}
			} else {
				// Multiple roles added
				rolesList := strings.Join(roleMentions, ", ")
				embed = &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s has received (%s)", m.Author.ID, userMention, rolesList),
				}
			}
		}
		
		msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "bc":
		// Bulk clear command: .bc
		// Delete the command message immediately
		err := s.ChannelMessageDelete(m.ChannelID, m.ID)
		if err != nil {
			log.Printf("Error deleting command message: %v", err)
		}
		
		// Fetch recent messages and delete bot messages and command messages
		go func() {
			// Small delay to ensure the command message is deleted first
			time.Sleep(100 * time.Millisecond)
			
			messages, err := s.ChannelMessages(m.ChannelID, 100, "", "", "")
			if err != nil {
				log.Printf("Error fetching messages for cleanup: %v", err)
				return
			}
			
			var messageIDs []string
			var botCount, commandCount int
			for _, msg := range messages {
				if msg.Author.Bot {
					messageIDs = append(messageIDs, msg.ID)
					botCount++
				} else if strings.HasPrefix(msg.Content, config.Prefix) {
					messageIDs = append(messageIDs, msg.ID)
					commandCount++
				}
			}
			
			log.Printf("BC: Found %d bot messages and %d command messages to delete", botCount, commandCount)
			
			// Delete messages with aggressive spam-clearing optimization
			// Use larger batches and more workers for spam situations
			batchSize := 25 // Increased batch size for spam
			numWorkers := runtime.NumCPU() * 4 // More workers for spam clearing
			
			log.Printf("Clearing %d messages with %d workers in batches of %d", len(messageIDs), numWorkers, batchSize)
			
			for i := 0; i < len(messageIDs); i += batchSize {
				end := i + batchSize
				if end > len(messageIDs) {
					end = len(messageIDs)
				}
				
				batch := messageIDs[i:end]
				
				// Delete batch in parallel with aggressive concurrency
				if numWorkers > len(batch) {
					numWorkers = len(batch)
				}
				
				messageChan := make(chan string, len(batch))
				var wg sync.WaitGroup
				
				// Start workers
				for j := 0; j < numWorkers; j++ {
					wg.Add(1)
					go func(workerID int) {
						defer wg.Done()
						for msgID := range messageChan {
							err := s.ChannelMessageDelete(m.ChannelID, msgID)
							if err != nil {
								// Don't log 404 errors as they're expected for already deleted messages
								if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "Unknown Message") {
									log.Printf("Worker %d: Error deleting message %s: %v", workerID, msgID, err)
								}
							}
						}
					}(j)
				}
				
				// Send messages to workers
				for _, msgID := range batch {
					messageChan <- msgID
				}
				close(messageChan)
				wg.Wait()
				
				// Minimal delay between batches for spam clearing
				if end < len(messageIDs) {
					time.Sleep(10 * time.Millisecond) // Reduced delay for spam
				}
			}
		}()

	case "ic":
		// Invite clear command: .ic - clears all Discord invite links from the channel
		// Delete the command message immediately
		err := s.ChannelMessageDelete(m.ChannelID, m.ID)
		if err != nil {
			log.Printf("Error deleting command message: %v", err)
		}
		
		// Clear tracked invite messages first
		if trackedMessages, exists := inviteMessages[m.ChannelID]; exists {
			for _, msgID := range trackedMessages {
				go func(id string) {
					err := s.ChannelMessageDelete(m.ChannelID, id)
					if err != nil {
						// Don't log 404 errors as they're expected for already deleted messages
						if !strings.Contains(err.Error(), "404") {
							log.Printf("Error deleting tracked invite message %s: %v", id, err)
						}
					}
				}(msgID)
			}
			// Clear the tracked messages
			delete(inviteMessages, m.ChannelID)
			saveInviteMessages()
		}
		
		// Also fetch recent messages and delete any untracked invite messages
		go func() {
			messages, err := s.ChannelMessages(m.ChannelID, 100, "", "", "")
			if err != nil {
				log.Printf("Error fetching messages for invite cleanup: %v", err)
				return
			}
			
			var inviteMessageIDs []string
			for _, msg := range messages {
				// Check if message contains Discord invite links
				content := strings.ToLower(msg.Content)
				if strings.Contains(content, "discord.gg/") || 
				   strings.Contains(content, "discord.com/invite/") || 
				   strings.Contains(content, "discordapp.com/invite/") {
					inviteMessageIDs = append(inviteMessageIDs, msg.ID)
				}
			}
			
			// Delete invite messages in parallel (unlimited concurrency for speed)
			for _, msgID := range inviteMessageIDs {
				go func(id string) {
					err := s.ChannelMessageDelete(m.ChannelID, id)
					if err != nil {
						// Don't log 404 errors as they're expected for already deleted messages
						if !strings.Contains(err.Error(), "404") {
							log.Printf("Error deleting invite message %s: %v", id, err)
						}
					}
				}(msgID)
			}
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: successfully cleared invite links", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}()

	case "filter":
		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		// Filter command: .filter add "word" - adds a word to the filter
		if len(parts) < 3 {
			return
		}
		
		if parts[1] == "add" {
			// Extract the word/phrase from the rest of the message
			// Join all parts after "add" to handle multi-word phrases
			word := strings.Join(parts[2:], " ")
			// Remove quotes if present
			word = strings.Trim(word, "\"")
			if word == "" {
				return
			}
			
			// Check if word is already in filter
			words := filteredWords[m.GuildID]
			for _, w := range words {
				if strings.ToLower(w) == strings.ToLower(word) {
					// Word already exists, show error message
					embed := &discordgo.MessageEmbed{
						Color: 0x2B2D31,
						Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: this word has already been added", m.Author.ID),
					}
					
					msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, msg.ID)
					}
					return
				}
			}
			
			// Add word to filter for this guild
			filteredWords[m.GuildID] = append(filteredWords[m.GuildID], word)
			log.Printf("Added word '%s' to filter for guild %s. Current words: %v", word, m.GuildID, filteredWords[m.GuildID])
			saveFilteredWords()
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: added (%s) to the **`filter`**", m.Author.ID, word),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else if parts[1] == "remove" {
			// Extract the word/phrase from the rest of the message
			// Join all parts after "remove" to handle multi-word phrases
			word := strings.Join(parts[2:], " ")
			// Remove quotes if present
			word = strings.Trim(word, "\"")
			if word == "" {
				return
			}
			
			// Check if word exists in filter before removing
			words := filteredWords[m.GuildID]
			wordExists := false
			for _, w := range words {
				if strings.ToLower(w) == strings.ToLower(word) {
					wordExists = true
					break
				}
			}
			
			if !wordExists {
				// Word doesn't exist in filter, show error message
				embed := &discordgo.MessageEmbed{
					Color: 0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: this word is not in the filter", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Remove word from filter for this guild
			if words, exists := filteredWords[m.GuildID]; exists {
				var newWords []string
				for _, w := range words {
					if strings.ToLower(w) != strings.ToLower(word) {
						newWords = append(newWords, w)
					}
				}
				filteredWords[m.GuildID] = newWords
				saveFilteredWords()
			}
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: removed (%s) from the **`filter`**", m.Author.ID, word),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}
		
		if parts[1] == "list" {
			// Show filtered words for this guild
			words := filteredWords[m.GuildID]
			if len(words) == 0 {
				embed := &discordgo.MessageEmbed{
					Color: 0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: no words are currently filtered", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Create list of filtered words
			wordList := strings.Join(words, "`, `")
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: filtered words: `%s`", m.Author.ID, wordList),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}

	case "antinuke":
		// Check if user is antinuke admin or server owner
		if !isAntinukeAdmin(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		// Antinuke command: .antinuke true/false, .antinuke board, .antinuke kick threshold=, .antinuke admin @user
		if len(parts) < 2 {
			return
		}
		
		// Initialize antinuke settings for this guild if not exists
		if antinukeSettings[m.GuildID] == nil {
			antinukeSettings[m.GuildID] = &AntinukeSettings{
				Enabled:         false,
				KickProtection:  true,
				BanProtection:   true,
				ServerProtection: true,
				VanityProtection: true,
				BotProtection:   false,
				RoleProtection:  false,
				ChannelProtection: false,
				WebhookProtection: false,
				KickThreshold:   5,
				KickPunishment:  "kick",
				Admins:         []string{},
			}
		}
		
		if parts[1] == "true" {
			// Enable antinuke
			antinukeSettings[m.GuildID].Enabled = true
			saveAntinukeSettings()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: antinuke has been enabled", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else if parts[1] == "false" {
			// Disable antinuke
			antinukeSettings[m.GuildID].Enabled = false
			saveAntinukeSettings()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: antinuke has been disabled", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else if parts[1] == "board" {
			// Show antinuke board
			settings := antinukeSettings[m.GuildID]
			
			// Get overall antinuke status
			antinukeStatus := "<:whitex:1423784975471214777>"
			if settings.Enabled {
				antinukeStatus = "<:checkwhite:1423784977149198376>"
			}
			
			// Get status emojis
			kickStatus := "<:whitex:1423784975471214777>"
			if settings.KickProtection {
				kickStatus = "<:checkwhite:1423784977149198376>"
			}
			
			banStatus := "<:whitex:1423784975471214777>"
			if settings.BanProtection {
				banStatus = "<:checkwhite:1423784977149198376>"
			}
			
			serverStatus := "<:whitex:1423784975471214777>"
			if settings.ServerProtection {
				serverStatus = "<:checkwhite:1423784977149198376>"
			}
			
			vanityStatus := "<:whitex:1423784975471214777>"
			if settings.VanityProtection {
				vanityStatus = "<:checkwhite:1423784977149198376>"
			}
			
			botStatus := "<:whitex:1423784975471214777>"
			if settings.BotProtection {
				botStatus = "<:checkwhite:1423784977149198376>"
			}
			
			roleStatus := "<:whitex:1423784975471214777>"
			if settings.RoleProtection {
				roleStatus = "<:checkwhite:1423784977149198376>"
			}
			
			channelStatus := "<:whitex:1423784975471214777>"
			if settings.ChannelProtection {
				channelStatus = "<:checkwhite:1423784977149198376>"
			}
			
			webhookStatus := "<:whitex:1423784975471214777>"
			if settings.WebhookProtection {
				webhookStatus = "<:checkwhite:1423784977149198376>"
			}
			
			embed := &discordgo.MessageEmbed{
				Title: "Antinuke Board",
				Color: 0x2B2D31,
				Fields: []*discordgo.MessageEmbedField{
					{
						Name:   "Antinuke System:",
						Value:  antinukeStatus,
						Inline: true,
					},
					{
						Name:   "Kick Protection:",
						Value:  kickStatus,
						Inline: true,
					},
					{
						Name:   "Ban Protection:",
						Value:  banStatus,
						Inline: true,
					},
					{
						Name:   "Server Protection:",
						Value:  serverStatus,
						Inline: true,
					},
					{
						Name:   "Vanity Protection:",
						Value:  vanityStatus,
						Inline: true,
					},
					{
						Name:   "Bot Protection:",
						Value:  botStatus,
						Inline: true,
					},
					{
						Name:   "Role Protection:",
						Value:  roleStatus,
						Inline: true,
					},
					{
						Name:   "Channel Protection:",
						Value:  channelStatus,
						Inline: true,
					},
					{
						Name:   "Webhook Protection:",
						Value:  webhookStatus,
						Inline: true,
					},
				},
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else if parts[1] == "kick" && len(parts) >= 3 {
			// Set kick threshold and punishment
			// Format: .antinuke kick threshold=5 punishment=kick
			threshold := 5
			punishment := "kick"
			
			for i := 2; i < len(parts); i++ {
				if strings.HasPrefix(parts[i], "threshold=") {
					if val, err := strconv.Atoi(strings.TrimPrefix(parts[i], "threshold=")); err == nil && val >= 1 && val <= 30 {
						threshold = val
					}
				} else if strings.HasPrefix(parts[i], "punishment=") {
					p := strings.TrimPrefix(parts[i], "punishment=")
					if p == "kick" || p == "ban" || p == "strip" {
						punishment = p
					}
				}
			}
			
			antinukeSettings[m.GuildID].KickThreshold = threshold
			antinukeSettings[m.GuildID].KickPunishment = punishment
			saveAntinukeSettings()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: kick protection set to threshold %d with %s punishment", m.Author.ID, threshold, punishment),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else if parts[1] == "bot" && len(parts) >= 3 {
			// Bot protection: .antinuke bot on/off
			if parts[2] == "on" {
				antinukeSettings[m.GuildID].BotProtection = true
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Bot protection has been enabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else if parts[2] == "off" {
				antinukeSettings[m.GuildID].BotProtection = false
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Bot protection has been disabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "role" && len(parts) >= 3 {
			// Role protection: .antinuke role on/off
			if parts[2] == "on" {
				antinukeSettings[m.GuildID].RoleProtection = true
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role protection has been enabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else if parts[2] == "off" {
				antinukeSettings[m.GuildID].RoleProtection = false
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Role protection has been disabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "channel" && len(parts) >= 3 {
			// Channel protection: .antinuke channel on/off
			if parts[2] == "on" {
				antinukeSettings[m.GuildID].ChannelProtection = true
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Channel protection has been enabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else if parts[2] == "off" {
				antinukeSettings[m.GuildID].ChannelProtection = false
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Channel protection has been disabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "webhook" && len(parts) >= 3 {
			// Webhook protection: .antinuke webhook on/off
			if parts[2] == "on" {
				antinukeSettings[m.GuildID].WebhookProtection = true
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Webhook protection has been enabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else if parts[2] == "off" {
				antinukeSettings[m.GuildID].WebhookProtection = false
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Webhook protection has been disabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "ban" && len(parts) >= 3 {
			// Ban protection: .antinuke ban on/off
			if parts[2] == "on" {
				antinukeSettings[m.GuildID].BanProtection = true
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Ban protection has been enabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else if parts[2] == "off" {
				antinukeSettings[m.GuildID].BanProtection = false
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Ban protection has been disabled", m.Author.ID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "admin" && len(parts) >= 3 {
			// Admin management: .antinuke admin @user
			log.Printf("Antinuke admin command detected from %s", m.Author.Username)
			// Only server owner or antinuke owner can add/remove admins
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				log.Printf("User %s is not server owner or antinuke owner, sending permission error", m.Author.Username)
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			log.Printf("User %s is server owner or antinuke owner, proceeding with admin management", m.Author.Username)
			
			// Extract user ID from mention, ID, or username
			targetUserID, _ := extractUserID(s, m.GuildID, parts[2])
			log.Printf("Processing user input: %s, resolved to: %s", parts[2], targetUserID)
			
			// Check if user is already an admin
			alreadyAdmin := false
			log.Printf("Current admins: %v", antinukeSettings[m.GuildID].Admins)
			for _, adminID := range antinukeSettings[m.GuildID].Admins {
				if adminID == targetUserID {
					alreadyAdmin = true
					log.Printf("User %s is already an admin", targetUserID)
					break
				}
			}
			log.Printf("User %s already admin: %v", targetUserID, alreadyAdmin)
			
			if alreadyAdmin {
				// Remove from admins
				var newAdmins []string
				for _, adminID := range antinukeSettings[m.GuildID].Admins {
					if adminID != targetUserID {
						newAdmins = append(newAdmins, adminID)
					}
				}
				antinukeSettings[m.GuildID].Admins = newAdmins
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> can no longer manage the antinuke system", m.Author.ID, targetUserID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else {
				// Add to admins
				antinukeSettings[m.GuildID].Admins = append(antinukeSettings[m.GuildID].Admins, targetUserID)
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> can now manage the antinuke system", m.Author.ID, targetUserID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else if parts[1] == "owner" && len(parts) >= 3 {
			// Owner management: .antinuke owner @user
			log.Printf("Antinuke owner command detected from %s", m.Author.Username)
			// Only server owner can add/remove owners
			if !isServerOwner(s, m.GuildID, m.Author.ID) {
				log.Printf("User %s is not server owner, sending permission error", m.Author.Username)
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			log.Printf("User %s is server owner, proceeding with owner management", m.Author.Username)
			
			// Extract user ID from mention, ID, or username
			targetUserID, _ := extractUserID(s, m.GuildID, parts[2])
			log.Printf("Processing user input: %s, resolved to: %s", parts[2], targetUserID)
			
			// Check if user is already an owner
			alreadyOwner := false
			log.Printf("Current owners: %v", antinukeSettings[m.GuildID].Owners)
			for _, ownerID := range antinukeSettings[m.GuildID].Owners {
				if ownerID == targetUserID {
					alreadyOwner = true
					log.Printf("User %s is already an owner", targetUserID)
					break
				}
			}
			log.Printf("User %s already owner: %v", targetUserID, alreadyOwner)
			
			if alreadyOwner {
				// Remove from owners
				var newOwners []string
				for _, ownerID := range antinukeSettings[m.GuildID].Owners {
					if ownerID != targetUserID {
						newOwners = append(newOwners, ownerID)
					}
				}
				antinukeSettings[m.GuildID].Owners = newOwners
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> can no longer manage filters and other server settings", m.Author.ID, targetUserID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			} else {
				// Add to owners
				antinukeSettings[m.GuildID].Owners = append(antinukeSettings[m.GuildID].Owners, targetUserID)
				saveAntinukeSettings()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> can now manage filters and other server settings", m.Author.ID, targetUserID),
				}
				
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		}

	case "drag":
		// Drag command: .drag @user (username or id also) - drags a person from a different voice channel into your current voice channel
		if len(parts) < 2 {
			return
		}
		
		// Check if the command user is in a voice channel
		userVoiceState, err := s.State.VoiceState(m.GuildID, m.Author.ID)
		if err != nil || userVoiceState == nil {
			// User is not in a voice channel - send error message
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: you must be in a voice channel!", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		// Extract user ID from mention, ID, or username
		targetUserID, _ := extractUserID(s, m.GuildID, parts[1])
		
		if targetUserID == "" {
			return
		}
		
		// Check if target user is in a voice channel
		targetVoiceState, err := s.State.VoiceState(m.GuildID, targetUserID)
		if err != nil || targetVoiceState == nil {
			// Target user is not in a voice channel
			return
		}
		
		// Check if target is already in the same voice channel
		if targetVoiceState.ChannelID == userVoiceState.ChannelID {
			return
		}
		
		// Move the target user to the command user's voice channel
		err = s.GuildMemberMove(m.GuildID, targetUserID, &userVoiceState.ChannelID)
		if err != nil {
			log.Printf("Error moving user: %v", err)
			return
		}
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: successfully dragged <@%s>", m.Author.ID, targetUserID),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "hide":
		// Hide command: .hide - hides channel from everyone except administrators
		channel, err := s.Channel(m.ChannelID)
		if err != nil {
			log.Printf("Error fetching channel: %v", err)
			return
		}
		
		// Get current permission overwrites
		overwrites := channel.PermissionOverwrites
		
		// Check if channel is already hidden (has @everyone denied view channel)
		isHidden := false
		for _, overwrite := range overwrites {
			if overwrite.Type == discordgo.PermissionOverwriteTypeRole && overwrite.ID == m.GuildID {
				if overwrite.Deny&discordgo.PermissionViewChannel != 0 {
					isHidden = true
					break
				}
			}
		}
		
		if isHidden {
			// Channel is hidden, unhide it
			// Remove @everyone overwrite or set it to allow view channel
			newOverwrites := []*discordgo.PermissionOverwrite{}
			for _, overwrite := range overwrites {
				if !(overwrite.Type == discordgo.PermissionOverwriteTypeRole && overwrite.ID == m.GuildID) {
					newOverwrites = append(newOverwrites, overwrite)
				}
			}
			
			// Update channel permissions
			_, err = s.ChannelEdit(m.ChannelID, &discordgo.ChannelEdit{
				PermissionOverwrites: newOverwrites,
				Position:             channel.Position,
			})
			
			if err != nil {
				log.Printf("Error unhiding channel: %v", err)
				return
			}
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the channel has been unlocked", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		} else {
			// Channel is visible, hide it
			// Save original permissions before hiding
			channelLocks[m.ChannelID] = &ChannelBackup{
				Name:                 channel.Name,
				Topic:                channel.Topic,
				NSFW:                 channel.NSFW,
				RateLimitPerUser:     channel.RateLimitPerUser,
				PermissionOverwrites: overwrites,
			}
			saveChannelLocks()
			
			// Create @everyone overwrite to deny view channel
			everyoneOverwrite := &discordgo.PermissionOverwrite{
				ID:    m.GuildID,
				Type:  discordgo.PermissionOverwriteTypeRole,
				Deny:  discordgo.PermissionViewChannel,
				Allow: 0,
			}
			
			// Add to existing overwrites
			newOverwrites := append(overwrites, everyoneOverwrite)
			
			// Update channel permissions
			_, err = s.ChannelEdit(m.ChannelID, &discordgo.ChannelEdit{
				PermissionOverwrites: newOverwrites,
				Position:             channel.Position,
			})
			
			if err != nil {
				log.Printf("Error hiding channel: %v", err)
				return
			}
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the channel has been locked", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		}

	case "lock":
		// Lock command: .lock - locks down a channel, only administrators can type
		// Check if channel is already locked
		if _, exists := channelLocks[m.ChannelID]; exists {
			// Channel is already locked, show error
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: this channel is already locked", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Get current channel permissions
		channel, err := s.Channel(m.ChannelID)
		if err != nil {
			log.Printf("Error fetching channel: %v", err)
			return
		}
		
		// Create new permission overwrites that deny @everyone from sending messages
		newOverwrites := []*discordgo.PermissionOverwrite{
			{
				ID:    m.GuildID, // @everyone role
				Type:  discordgo.PermissionOverwriteTypeRole,
				Deny:  discordgo.PermissionSendMessages,
				Allow: 0,
			},
		}
		
		// Update channel permissions
		_, err = s.ChannelEdit(m.ChannelID, &discordgo.ChannelEdit{
			PermissionOverwrites: newOverwrites,
			Position:             channel.Position,
		})
		
		if err != nil {
			log.Printf("Error locking channel: %v", err)
			return
		}
		
		// Save lock data for later restoration
		channelLocks[m.ChannelID] = &ChannelBackup{
			PermissionOverwrites: channel.PermissionOverwrites,
		}
		saveChannelLocks()
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color: 0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the channel has been locked", m.Author.ID),
		}
		
		msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "purge":
		// Purge command: .purge [amount] - deletes up to 100 messages from the channel
		if len(parts) < 2 {
			return
		}
		
		// Parse the amount
		amount, err := strconv.Atoi(parts[1])
		if err != nil || amount <= 0 {
			return
		}
		
		// Limit to 100 messages max
		if amount > 100 {
			amount = 100
		}
		
		// Delete the command message immediately
		s.ChannelMessageDelete(m.ChannelID, m.ID)
		
		// Fetch messages to delete
		messages, err := s.ChannelMessages(m.ChannelID, amount, "", "", "")
		if err != nil {
			log.Printf("Error fetching messages for purge: %v", err)
			return
		}
		
		// Delete messages in parallel for maximum speed (unlimited concurrency)
		for _, msg := range messages {
			go func(msgID string) {
				err := s.ChannelMessageDelete(m.ChannelID, msgID)
				if err != nil {
					// Don't log 404 errors as they're expected for already deleted messages
					if !strings.Contains(err.Error(), "404") {
						log.Printf("Error deleting message %s: %v", msgID, err)
					}
				}
			}(msg.ID)
		}

	case "unlock":
		// Unlock command: .unlock - unlocks a locked channel and restores previous permissions
		// Check if channel has saved lock data
		lockData, exists := channelLocks[m.ChannelID]
		if !exists {
			// No lock data found, channel might not be locked or wasn't locked by this bot
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: this channel is not locked or wasn't locked by this bot", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Get current channel to preserve position
		channel, err := s.Channel(m.ChannelID)
		if err != nil {
			log.Printf("Error fetching channel: %v", err)
			return
		}
		
		// Restore original permissions
		_, err = s.ChannelEdit(m.ChannelID, &discordgo.ChannelEdit{
			PermissionOverwrites: lockData.PermissionOverwrites,
			Position:             channel.Position,
		})
		
		if err != nil {
			log.Printf("Error unlocking channel: %v", err)
			return
		}
		
		// Remove from locks
		delete(channelLocks, m.ChannelID)
		saveChannelLocks()
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the channel has been unlocked", m.Author.ID),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "create":
		// Create command: .create #channel - creates a new channel
		if len(parts) < 2 {
			return
		}
		
		// Extract channel name from mention or direct input
		channelInput := parts[1]
		var channelName string
		
		if strings.HasPrefix(channelInput, "<#") && strings.HasSuffix(channelInput, ">") {
			// It's a channel mention, extract the name from the channel
			channelID := strings.TrimPrefix(strings.TrimSuffix(channelInput, ">"), "<#")
			channel, err := s.Channel(channelID)
			if err != nil {
				log.Printf("Error fetching channel: %v", err)
				return
			}
			channelName = channel.Name
		} else {
			// Direct channel name
			channelName = channelInput
		}
		
		// Create the new channel
		channel, err := s.GuildChannelCreate(m.GuildID, channelName, discordgo.ChannelTypeGuildText)
		if err != nil {
			log.Printf("Error creating channel: %v", err)
			return
		}
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: created the channel <#%s>", m.Author.ID, channel.ID),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "mute":
		// Mute command: .mute @user [duration] [reason] - mutes a user using Discord timeout
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Check role hierarchy
		if !canPerformActionOnUser(s, m.GuildID, m.Author.ID, userID) {
			sendRoleHierarchyError(s, m.ChannelID, m.Author.ID, userID)
			return
		}
		
		// Parse duration (default to 10 minutes if not specified)
		duration := 10 * time.Minute
		durationStr := "10 minutes"
		
		if len(parts) >= 3 {
			// Simple duration parsing
			durationInput := strings.ToLower(parts[2])
			if strings.Contains(durationInput, "minute") || strings.Contains(durationInput, "min") {
				// Extract number
				parts := strings.Fields(durationInput)
				if len(parts) > 0 {
					if num, err := strconv.Atoi(parts[0]); err == nil {
						duration = time.Duration(num) * time.Minute
						durationStr = fmt.Sprintf("%d minutes", num)
					}
				}
			} else if strings.Contains(durationInput, "second") || strings.Contains(durationInput, "sec") {
				// Extract number
				parts := strings.Fields(durationInput)
				if len(parts) > 0 {
					if num, err := strconv.Atoi(parts[0]); err == nil {
						duration = time.Duration(num) * time.Second
						durationStr = fmt.Sprintf("%d seconds", num)
					}
				}
			} else if strings.Contains(durationInput, "hour") || strings.Contains(durationInput, "hr") {
				// Extract number
				parts := strings.Fields(durationInput)
				if len(parts) > 0 {
					if num, err := strconv.Atoi(parts[0]); err == nil {
						duration = time.Duration(num) * time.Hour
						durationStr = fmt.Sprintf("%d hours", num)
					}
				}
			}
		}
		
		// Set timeout until now + duration
		timeoutUntil := time.Now().Add(duration)
		
		err := s.GuildMemberTimeout(m.GuildID, userID, &timeoutUntil)
		if err != nil {
			log.Printf("Error muting user: %v", err)
			return
		}
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: muted <@%s> for %s", m.Author.ID, userID, durationStr),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "unmute":
		// Unmute command: .unmute @user - unmutes a user who has been muted
		if len(parts) < 2 {
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, _ := extractUserID(s, m.GuildID, parts[1])
		if userID == "" {
			return
		}
		
		// Remove timeout (unmute)
		err := s.GuildMemberTimeout(m.GuildID, userID, nil)
		if err != nil {
			log.Printf("Error unmuting user: %v", err)
			return
		}
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> was unmuted", m.Author.ID, userID),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "test-snipe":
		// Test command to manually add a deleted message for testing
		if len(parts) < 2 {
			return
		}
		
		testMessage := strings.Join(parts[1:], " ")
		deletedMsg := &DeletedMessage{
			Content:   testMessage,
			Author:   m.Author.Username,
			AuthorID:  m.Author.ID,
			Timestamp: time.Now(),
			ChannelID: m.ChannelID,
		}
		
		if deletedMessages[m.ChannelID] == nil {
			deletedMessages[m.ChannelID] = make([]*DeletedMessage, 0)
		}
		
		deletedMessages[m.ChannelID] = append(deletedMessages[m.ChannelID], deletedMsg)
		saveDeletedMessages()
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Added test message: %s", m.Author.ID, testMessage),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}
		return
		
	case "test-real-snipe":
		// Test with a real message that gets captured properly
		// We'll manually add a real deleted message to test the snipe system
		testMsg := "This is a test message for snipe"
		deletedMsg := &DeletedMessage{
			Content:   testMsg,
			Author:   m.Author.Username,
			AuthorID:  m.Author.ID,
			Timestamp: time.Now(),
			ChannelID: m.ChannelID,
		}
		
		if deletedMessages[m.ChannelID] == nil {
			deletedMessages[m.ChannelID] = make([]*DeletedMessage, 0)
		}
		
		deletedMessages[m.ChannelID] = append(deletedMessages[m.ChannelID], deletedMsg)
		saveDeletedMessages()
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Added real test message: %s", m.Author.ID, testMsg),
		}
		
		sentEmbed, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentEmbed.ID)
		}
		return
		

	case "snipe", "s":
		// Snipe command: .snipe/.s [number] - shows deleted messages (1-10)
		limit := 1 // Default to 1
		
		if len(parts) >= 2 {
			if num, err := strconv.Atoi(parts[1]); err == nil && num >= 1 && num <= 10 {
				limit = num
			} else {
				// Invalid number, default to 1
				limit = 1
			}
		}
		
		// Check if snipe cache was cleared due to filter
		if _, exists := deletedMessages[m.ChannelID]; !exists {
			// Snipe cache was cleared, show error embed
			log.Printf("Snipe command: Snipe cache was cleared for channel %s", m.ChannelID)
			embed := &discordgo.MessageEmbed{
				Color: 0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: i haven't seen anything around these parts", m.Author.ID),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Get deleted messages for this channel
		messages, exists := deletedMessages[m.ChannelID]
		log.Printf("Snipe command: Channel %s has %d deleted messages", m.ChannelID, len(messages))
		log.Printf("Snipe command: All deleted messages map: %+v", deletedMessages)
		
		if !exists || len(messages) == 0 {
			// No deleted messages found
			log.Printf("Snipe command: No deleted messages found for channel %s", m.ChannelID)
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: i haven't seen anything around these parts", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		// Filter messages older than 2 hours and exclude "Unknown User" messages
		cutoff := time.Now().Add(-2 * time.Hour)
		recentMessages := make([]*DeletedMessage, 0)
		for _, msg := range messages {
			if msg.Timestamp.After(cutoff) && msg.Author != "Unknown User" && msg.AuthorID != "unknown" {
				recentMessages = append(recentMessages, msg)
			}
		}
		
		if len(recentMessages) == 0 {
			// No recent deleted messages
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: i haven't seen anything around these parts", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		// Get the requested number of messages (from most recent)
		start := len(recentMessages) - limit
		if start < 0 {
			start = 0
		}
		selectedMessages := recentMessages[start:]
		
		// Log all messages to see what we have
		log.Printf("Snipe command: All recent messages:")
		for i, msg := range recentMessages {
			log.Printf("  Message %d: Author=%s, Content=%s, Time=%s", i, msg.Author, msg.Content, msg.Timestamp.Format("15:04:05"))
		}
		
		log.Printf("Snipe command: Selected %d messages for display", len(selectedMessages))
		for i, msg := range selectedMessages {
			log.Printf("Snipe command: Message %d - Author: %s, Content: %s, Timestamp: %s", i, msg.Author, msg.Content, msg.Timestamp.Format("15:04:05"))
		}
		
		// Create embed with deleted messages
		description := ""
		var imageURL string
		var videoURL string
		var hasMedia bool
		
		for i, msg := range selectedMessages {
			if i > 0 {
				description += "\n\n"
			}
			
			// Handle attachments first - use the first image/video for embed display
			if len(msg.Attachments) > 0 {
				log.Printf("Snipe command: Processing %d attachments: %v", len(msg.Attachments), msg.Attachments)
				hasMedia = true
				// For the first message with attachments, set the embed image/video
				if imageURL == "" && videoURL == "" {
					for _, attachment := range msg.Attachments {
						// Check if it's a video (common video extensions)
						if strings.Contains(strings.ToLower(attachment), ".mp4") || 
						   strings.Contains(strings.ToLower(attachment), ".mov") || 
						   strings.Contains(strings.ToLower(attachment), ".webm") || 
						   strings.Contains(strings.ToLower(attachment), ".avi") {
							videoURL = attachment
							break
						}
						// Check if it's an image (common image extensions)
						if strings.Contains(strings.ToLower(attachment), ".png") || 
						   strings.Contains(strings.ToLower(attachment), ".jpg") || 
						   strings.Contains(strings.ToLower(attachment), ".jpeg") || 
						   strings.Contains(strings.ToLower(attachment), ".gif") || 
						   strings.Contains(strings.ToLower(attachment), ".webp") {
							imageURL = attachment
							break
						}
					}
					
					// If no specific extension found, try to determine by URL pattern
					// Discord CDN URLs for videos often don't have extensions in the URL
					if videoURL == "" && imageURL == "" && len(msg.Attachments) > 0 {
						// For now, assume any attachment without a clear image extension is a video
						// This is a fallback for Discord's CDN URLs
						attachment := msg.Attachments[0]
						if !strings.Contains(strings.ToLower(attachment), ".png") && 
						   !strings.Contains(strings.ToLower(attachment), ".jpg") && 
						   !strings.Contains(strings.ToLower(attachment), ".jpeg") && 
						   !strings.Contains(strings.ToLower(attachment), ".gif") && 
						   !strings.Contains(strings.ToLower(attachment), ".webp") {
							// Likely a video if it's not a known image format
							videoURL = attachment
						}
					}
				}
				// Don't show any content when we have media attachments
			} else {
				// Show the message content for non-attachment messages
				description += msg.Content
			}
			
			// Also check if the message content itself is a media URL
			if msg.Content != "" && imageURL == "" && videoURL == "" {
				content := strings.ToLower(msg.Content)
				// Check if it's a Discord CDN URL with media extension
				if strings.Contains(content, "cdn.discordapp.com/attachments/") {
					hasMedia = true
					// Check if it's a video
					if strings.Contains(content, ".mp4") || 
					   strings.Contains(content, ".mov") || 
					   strings.Contains(content, ".webm") || 
					   strings.Contains(content, ".avi") {
						videoURL = msg.Content
					}
					// Check if it's an image
					if strings.Contains(content, ".png") || 
					   strings.Contains(content, ".jpg") || 
					   strings.Contains(content, ".jpeg") || 
					   strings.Contains(content, ".gif") || 
					   strings.Contains(content, ".webp") {
						imageURL = msg.Content
					}
				}
			}
		}
		
		// If we have media, don't show description at all
		if hasMedia {
			description = ""
		}
		
		log.Printf("Snipe command: Final description: %s", description)
		
		// Get the most recent message for avatar
		var avatarURL string
		var authorName string
		if len(selectedMessages) > 0 {
			recentMsg := selectedMessages[len(selectedMessages)-1]
			authorName = recentMsg.Author
			
			// Try to get the user's avatar
			if recentMsg.AuthorID != "unknown" && recentMsg.AuthorID != "deleted" {
				user, err := s.User(recentMsg.AuthorID)
				if err == nil && user != nil {
					avatarURL = user.AvatarURL("128") // Get 128x128 avatar
					log.Printf("Snipe command: Got avatar URL for user %s: %s", recentMsg.Author, avatarURL)
				} else {
					log.Printf("Snipe command: Failed to get user info for %s: %v", recentMsg.AuthorID, err)
				}
			}
		}
		
		// Calculate time ago for the most recent message
		var timeAgo string
		if len(selectedMessages) > 0 {
			recentMsg := selectedMessages[len(selectedMessages)-1]
			timeDiff := time.Since(recentMsg.Timestamp)
			
			if timeDiff < time.Minute {
				seconds := int(timeDiff.Seconds())
				if seconds == 1 {
					timeAgo = "Deleted a second ago"
				} else {
					timeAgo = fmt.Sprintf("Deleted %d seconds ago", seconds)
				}
			} else if timeDiff < time.Hour {
				minutes := int(timeDiff.Minutes())
				if minutes == 1 {
					timeAgo = "Deleted a minute ago"
				} else {
					timeAgo = fmt.Sprintf("Deleted %d minutes ago", minutes)
				}
			} else {
				hours := int(timeDiff.Hours())
				if hours == 1 {
					timeAgo = "Deleted an hour ago"
				} else {
					timeAgo = fmt.Sprintf("Deleted %d hours ago", hours)
				}
			}
		}
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: description,
			Author: &discordgo.MessageEmbedAuthor{
				Name:    authorName,
				IconURL: avatarURL,
			},
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("Today at %s | %s | Page 1/%d", 
					selectedMessages[len(selectedMessages)-1].Timestamp.In(time.FixedZone("EST", -5*60*60)).Format("3:04 PM"),
					timeAgo,
					len(recentMessages)),
			},
		}
		
		// Add image or video to embed
		if imageURL != "" {
			embed.Image = &discordgo.MessageEmbedImage{
				URL: imageURL,
			}
			log.Printf("Snipe command: Added image to embed: %s", imageURL)
		} else if videoURL != "" {
			embed.Video = &discordgo.MessageEmbedVideo{
				URL: videoURL,
			}
			log.Printf("Snipe command: Added video to embed: %s", videoURL)
		} else {
			log.Printf("Snipe command: No media detected - imageURL='%s', videoURL='%s'", imageURL, videoURL)
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "saved":
		// Saved command: .saved [number] - shows permanently saved deleted messages (server owners and antinuke owners only)
		// Check if user is server owner or antinuke owner
		guild, err := s.Guild(m.GuildID)
		if err != nil {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: error getting guild info", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		if m.Author.ID != guild.OwnerID && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: you don't have permission to use this command", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		limit := 5 // Default to 5
		
		if len(parts) >= 2 {
			if num, err := strconv.Atoi(parts[1]); err == nil && num >= 1 && num <= 20 {
				limit = num
			} else {
				// Invalid number, default to 5
				limit = 5
			}
		}
		
		// Get permanently saved messages for this guild
		messages, exists := permanentDeletedMessages[m.GuildID]
		log.Printf("Saved command: Guild %s has %d permanently saved messages", m.GuildID, len(messages))
		log.Printf("Saved command: User %s is antinuke owner: %v", m.Author.ID, isAntinukeOwner(s, m.GuildID, m.Author.ID))
		log.Printf("Saved command: Guild owner: %s, User: %s", guild.OwnerID, m.Author.ID)
		
		if !exists || len(messages) == 0 {
			// No saved messages found
			log.Printf("Saved command: No saved messages found for guild %s", m.GuildID)
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: no permanently saved messages found", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		// Get the most recent messages (up to limit)
		start := len(messages) - limit
		if start < 0 {
			start = 0
		}
		recentMessages := messages[start:]
		
		// Create embed for saved messages
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Title:       "🔒 Permanently Saved Messages",
			Description: fmt.Sprintf("Showing %d of %d saved messages", len(recentMessages), len(messages)),
			Footer: &discordgo.MessageEmbedFooter{
				Text: "Only server owners and antinuke owners can view these",
			},
		}
		
		// Add fields for each message
		for i, msg := range recentMessages {
			// Get channel name
			channel, err := s.Channel(msg.ChannelID)
			channelName := "Unknown Channel"
			if err == nil && channel != nil {
				channelName = channel.Name
			}
			
			// Format timestamp
			timeStr := msg.DeletedAt.Format("Jan 2, 2006 3:04 PM")
			
			// Truncate content if too long
			content := msg.Content
			if len(content) > 200 {
				content = content[:200] + "..."
			}
			
			// Add attachment info if present
			attachmentInfo := ""
			if len(msg.Attachments) > 0 {
				attachmentInfo = fmt.Sprintf("\n📎 %d attachment(s)", len(msg.Attachments))
			}
			
			// Add embed info if present
			embedInfo := ""
			if len(msg.Embeds) > 0 {
				embedInfo = fmt.Sprintf("\n📋 %d embed(s)", len(msg.Embeds))
			}
			
			fieldValue := fmt.Sprintf("**Author:** %s\n**Channel:** #%s\n**Time:** %s\n**Content:** %s%s%s", 
				msg.AuthorName, channelName, timeStr, content, attachmentInfo, embedInfo)
			
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
				Name:   fmt.Sprintf("Message %d", i+1),
				Value:  fieldValue,
				Inline: false,
			})
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "cs", "clearsnipe":
		// Clear snipe command: .cs/.clear-snipe - clears the snipe cache for the current channel
		// Clear deleted messages for this channel
		delete(deletedMessages, m.ChannelID)
		saveDeletedMessages()
		
		// Send success embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <#%s>'s snipes have been cleared", m.Author.ID, m.ChannelID),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "av", "avatar":
		// Avatar command: .av/.avatar [user] - shows user's avatar
		// Or: .av/.avatar off - disables avatar command in this channel
		
		if len(parts) >= 2 && parts[1] == "off" {
			// Avatar off command - disable avatar command in this channel
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the avatar command has been turned off", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		if len(parts) >= 2 && parts[1] == "on" {
			// Avatar on command - enable avatar command in this channel
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: the avatar command has been turned on", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		var targetUserID string
		var targetUsername string
		
		if len(parts) >= 2 {
			// User specified, extract user ID
			userID, username := extractUserID(s, m.GuildID, parts[1])
			if userID == "" {
				// User not found
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: user not found", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			targetUserID = userID
			targetUsername = username
		} else {
			// No user specified, use command author
			targetUserID = m.Author.ID
			targetUsername = m.Author.Username
		}
		
		// Get target user info
		user, err := s.User(targetUserID)
		if err != nil {
			// Fallback: try to get from guild members
			members, err := s.GuildMembers(m.GuildID, "", 1000)
			if err == nil {
				for _, member := range members {
					if member.User.ID == targetUserID {
						user = member.User
						break
					}
				}
			}
			// If still not found, use a default
			if user == nil {
				user = &discordgo.User{ID: targetUserID, Username: targetUsername}
			}
		}
		
		// Get target user's avatar URL
		targetAvatarURL := user.AvatarURL("1024") // Get high quality avatar
		if targetAvatarURL == "" {
			// Use Discord's default avatar URL
			discriminator, _ := strconv.Atoi(user.Discriminator)
			targetAvatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
		}
		
		// Get command user's avatar URL
		commandAvatarURL := m.Author.AvatarURL("1024")
		if commandAvatarURL == "" {
			// Use Discord's default avatar URL
			discriminator, _ := strconv.Atoi(m.Author.Discriminator)
			commandAvatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
		}
		
		// Create embed with target user's avatar as main image only
		embed := &discordgo.MessageEmbed{
			Color: 0x2B2D31,
			Author: &discordgo.MessageEmbedAuthor{
				Name:    user.Username,
				IconURL: targetAvatarURL,
			},
			Image: &discordgo.MessageEmbedImage{
				URL: targetAvatarURL,
			},
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "vchours", "vch":
		// VC Hours command: .vchours [user] - shows user's voice channel hours
		var targetUserID string
		var targetUsername string
		
		if len(parts) >= 2 {
			// User specified, extract user ID
			userID, username := extractUserID(s, m.GuildID, parts[1])
			if userID == "" {
				// User not found
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: user not found", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			targetUserID = userID
			targetUsername = username
		} else {
			// No user specified, use command author
			targetUserID = m.Author.ID
			targetUsername = m.Author.Username
		}
		
		// Get VC hours for the user
		key := fmt.Sprintf("%s_%s", targetUserID, m.GuildID)
		vcHour, exists := vcHours[key]
		
		if !exists {
			// User has no VC hours recorded
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: %s has no voice channel hours recorded", m.Author.ID, targetUsername),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			return
		}
		
		// Calculate current hours (including time currently in VC)
		currentHours := vcHour.Hours
		if vcHour.LastUpdate != (time.Time{}) {
			// Add time since last update if they're currently in VC
			timeSinceUpdate := time.Since(vcHour.LastUpdate)
			currentHours += timeSinceUpdate.Hours()
		}
		
		// Format hours nicely
		hoursStr := fmt.Sprintf("%.2f", currentHours)
		if currentHours >= 24 {
			days := int(currentHours / 24)
			remainingHours := currentHours - float64(days*24)
			hoursStr = fmt.Sprintf("%d days, %.2f hours", days, remainingHours)
		}
		
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s has spent **%s** in voice channels", m.Author.ID, targetUsername, hoursStr),
		}
		
		sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

	case "vcrole", "vcr":
		// VC Role command: .vcrole add/remove/list - manages VC role thresholds
		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		if len(parts) < 2 {
			return
		}
		
		if parts[1] == "add" {
			// Add VC role threshold: .vcrole add @role 10.5
			if len(parts) < 4 {
				return
			}
			
			// Extract role ID
			roleID := ""
			roleName := ""
			if strings.HasPrefix(parts[2], "<@&") && strings.HasSuffix(parts[2], ">") {
				// Role mention
				roleID = strings.TrimPrefix(strings.TrimSuffix(parts[2], ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else {
				// Role name or ID
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if role.ID == parts[2] || strings.EqualFold(role.Name, parts[2]) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				// Role not found
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: role not found", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			
			// Parse hours
			hours, err := strconv.ParseFloat(parts[3], 64)
			if err != nil {
				// Invalid hours
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: invalid hours value", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			
			// Add threshold
			if vcRoleThresholds[m.GuildID] == nil {
				vcRoleThresholds[m.GuildID] = make([]VCRoleThreshold, 0)
			}
			
			// Check if threshold already exists
			for _, threshold := range vcRoleThresholds[m.GuildID] {
				if threshold.RoleID == roleID {
					// Update existing threshold
					threshold.Hours = hours
					saveVCRoleThresholds()
					
					embed := &discordgo.MessageEmbed{
						Color:       0x2B2D31,
						Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: updated %s threshold to %.2f hours", m.Author.ID, roleName, hours),
					}
					
					sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, sentMsg.ID)
					}
					return
				}
			}
			
			// Add new threshold
			vcRoleThresholds[m.GuildID] = append(vcRoleThresholds[m.GuildID], VCRoleThreshold{
				RoleID: roleID,
				Hours:  hours,
			})
			saveVCRoleThresholds()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: added %s threshold at %.2f hours", m.Author.ID, roleName, hours),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			
		} else if parts[1] == "remove" {
			// Remove VC role threshold: .vcrole remove @role
			if len(parts) < 3 {
				return
			}
			
			// Extract role ID
			roleID := ""
			roleName := ""
			if strings.HasPrefix(parts[2], "<@&") && strings.HasSuffix(parts[2], ">") {
				// Role mention
				roleID = strings.TrimPrefix(strings.TrimSuffix(parts[2], ">"), "<@&")
				// Get role name
				role, err := s.State.Role(m.GuildID, roleID)
				if err == nil {
					roleName = role.Name
				}
			} else {
				// Role name or ID
				roles, err := s.GuildRoles(m.GuildID)
				if err == nil {
					for _, role := range roles {
						if role.ID == parts[2] || strings.EqualFold(role.Name, parts[2]) {
							roleID = role.ID
							roleName = role.Name
							break
						}
					}
				}
			}
			
			if roleID == "" {
				// Role not found
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: role not found", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			
			// Remove threshold
			thresholds := vcRoleThresholds[m.GuildID]
			for i, threshold := range thresholds {
				if threshold.RoleID == roleID {
					// Remove this threshold
					vcRoleThresholds[m.GuildID] = append(thresholds[:i], thresholds[i+1:]...)
					saveVCRoleThresholds()
					
					embed := &discordgo.MessageEmbed{
						Color:       0x2B2D31,
						Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: removed %s threshold", m.Author.ID, roleName),
					}
					
					sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, sentMsg.ID)
					}
					return
				}
			}
			
			// Threshold not found
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: threshold not found", m.Author.ID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			
		} else if parts[1] == "list" {
			// List VC role thresholds: .vcrole list
			thresholds := vcRoleThresholds[m.GuildID]
			if len(thresholds) == 0 {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: no VC role thresholds set", m.Author.ID),
				}
				
				sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, sentMsg.ID)
				}
				return
			}
			
			// Sort thresholds by hours (ascending)
			sort.Slice(thresholds, func(i, j int) bool {
				return thresholds[i].Hours < thresholds[j].Hours
			})
			
			description := ""
			for i, threshold := range thresholds {
				// Get role name
				role, err := s.State.Role(m.GuildID, threshold.RoleID)
				roleName := "Unknown Role"
				if err == nil {
					roleName = role.Name
				}
				
				if i > 0 {
					description += "\n"
				}
				description += fmt.Sprintf("**%d.** %s - %.2f hours", i+1, roleName, threshold.Hours)
			}
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Title:       "VC Role Thresholds",
				Description: description,
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		}


	case "boost":
		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		// Boost command: .boost true/false or .boost add #channel [message]
		if len(parts) < 2 {
			return
		}
		
		if parts[1] == "true" || parts[1] == "false" {
			// Enable/disable boost messages
			enabled := parts[1] == "true"
			
			// Get or create boost settings for this guild
			if boostSettings[m.GuildID] == nil {
				boostSettings[m.GuildID] = &BoostSettings{}
			}
			
			boostSettings[m.GuildID].Enabled = enabled
			saveBoostSettings()
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: boost messages %s", m.Author.ID, func() string { if enabled { return "enabled" } else { return "disabled" } }()),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		} else if parts[1] == "add" {
			// Add boost channel and message
			if len(parts) < 3 {
				return
			}
			
			// Extract channel ID from mention
			channelInput := parts[2]
			var channelID string
			
			if strings.HasPrefix(channelInput, "<#") && strings.HasSuffix(channelInput, ">") {
				channelID = strings.TrimPrefix(strings.TrimSuffix(channelInput, ">"), "<#")
			} else if len(channelInput) >= 17 && len(channelInput) <= 20 {
				// Check if it's a direct channel ID
				isNumeric := true
				for _, char := range channelInput {
					if char < '0' || char > '9' {
						isNumeric = false
						break
					}
				}
				if isNumeric {
					channelID = channelInput
				}
			}
			
			if channelID == "" {
				return
			}
			
			// Get message content (everything after channel)
			message := ""
			if len(parts) > 3 {
				message = strings.Join(parts[3:], " ")
			}
			
			// Get or create boost settings for this guild
			if boostSettings[m.GuildID] == nil {
				boostSettings[m.GuildID] = &BoostSettings{}
			}
			
			boostSettings[m.GuildID].ChannelID = channelID
			boostSettings[m.GuildID].Message = message
			boostSettings[m.GuildID].Enabled = true
			saveBoostSettings()
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: boost messages set to <#%s>", m.Author.ID, channelID),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		}

	case "alias":
		// Alias command: .alias add <alias> <command> or .alias remove <alias>
		if len(parts) < 2 {
			return
		}
		
		if parts[1] == "add" {
			// Add alias: .alias add <alias> <command>
			if len(parts) < 4 {
				return
			}
			
			alias := parts[2]
			command := parts[3]
			
			// Check if alias already exists
			if _, exists := aliases[alias]; exists {
				return
			}
			
			// Add the alias
			aliases[alias] = command
			saveAliases()
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: alias added for **`%s`**", m.Author.ID, command),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		} else if parts[1] == "remove" {
			// Remove alias: .alias remove <alias>
			if len(parts) < 3 {
				return
			}
			
			alias := parts[2]
			
			// Check if alias exists
			if _, exists := aliases[alias]; !exists {
				return
			}
			
			// Remove the alias
			delete(aliases, alias)
			saveAliases()
			
			// Send success embed
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: removed alias `%s`", m.Author.ID, alias),
			}
			
			sentMsg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
		}

	case "help":
		// Help command
		embed := &discordgo.MessageEmbed{
			Color: 0x2B2D31,
			Title: "🤖 Bot Commands",
			Description: "Here are all available commands:",
			Fields: []*discordgo.MessageEmbedField{
				{
					Name:   "General Commands",
					Value:  "`.test` - Test bot functionality\n`.help` - Show this help message\n`.alias add <alias> <command>` - Add command alias\n`.alias remove <alias>` - Remove command alias\n`.boost true/false` - Enable/disable boost messages\n`.boost add #channel [message]` - Set boost channel and message\n`.snipe/.s [1-10]` - Show deleted messages (last 2 hours)",
					Inline: false,
				},
				{
					Name:   "Moderation Commands",
					Value:  "`.kick @user [reason]` - Kick a user\n`.ban @user [reason]` - Ban a user\n`.mute @user [duration]` - Mute a user (Discord timeout)\n`.unmute @user` - Unmute a user\n`.grant @user @role [duration] [unit]` - Grant role temporarily\n`.role @user @role [@role2] [@role3]` - Toggle roles\n`.bc` - Bulk clear (delete command message)\n`.hide` - Hide/unhide channel (toggle)\n`.unlock` - Unlock channel and restore permissions\n`.create #channel` - Create a new channel",
					Inline: false,
				},
				{
					Name:   "Voice Commands",
					Value:  "`.drag @user` - Drag user to your voice channel (must be in VC)",
					Inline: false,
				},
				{
					Name:   "Role Management Commands",
					Value:  "`.role create <name> [color] [hoist] [mentionable]` - Create a role\n`.role delete <name_or_id>` - Delete a role\n`.role hoist @role` - Toggle role hoisting",
					Inline: false,
				},
				{
					Name:   "Channel Commands",
					Value:  "`.nuke` - Nuke the current channel",
					Inline: false,
				},
			},
		}
		
		msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
		if err == nil {
			addBotMessage(m.ChannelID, msg.ID)
		}

	case "nuke":
		log.Println("NUKE MESSAGE COMMAND DETECTED!")
		
		// Check if user is server owner, antinuke owner, or antinuke admin
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) && !isAntinukeAdmin(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		// Get current channel info before nuking
		channel, err := s.Channel(m.ChannelID)
		if err != nil {
			log.Printf("Error getting channel info: %v", err)
			return
		}
		
		// Backup channel data with actual channel info
		channelID := m.ChannelID
		channelBackups[channelID] = &ChannelBackup{
			ID:                   channelID,
			GuildID:              m.GuildID,
			Name:                 channel.Name,
			Position:             channel.Position,
			Topic:                channel.Topic,
			NSFW:                 channel.NSFW,
			RateLimitPerUser:     channel.RateLimitPerUser,
			ParentID:             channel.ParentID, // Store category ID
			PermissionOverwrites: channel.PermissionOverwrites,
		}
		log.Printf("Backing up channel %s with %d permission overwrites", channel.Name, len(channel.PermissionOverwrites))
		saveChannelBackups()

		// Create confirmation embed
		embed := &discordgo.MessageEmbed{
			Color:       0x2B2D31,
			Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: are you sure you want to nuke this channel?", m.Author.ID),
		}

		// Create confirmation buttons
		components := []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    "Approve",
						Style:    discordgo.PrimaryButton,
						CustomID: fmt.Sprintf("nuke_approve_%s", channelID),
						Emoji: discordgo.ComponentEmoji{
							Name: "checkwhite",
							ID:   "1423784977149198376",
						},
					},
					discordgo.Button{
						Label:    "Decline",
						Style:    discordgo.PrimaryButton,
						CustomID: fmt.Sprintf("nuke_decline_%s", channelID),
						Emoji: discordgo.ComponentEmoji{
							Name: "whitex",
							ID:   "1423784975471214777",
						},
					},
				},
			},
		}

		// Send message with embed and buttons
		msg := &discordgo.MessageSend{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		}
		sentMsg, err := s.ChannelMessageSendComplex(m.ChannelID, msg)
		if err == nil {
			addBotMessage(m.ChannelID, sentMsg.ID)
		}

		// Start timeout timer
		go func() {
			time.Sleep(20 * time.Second)
			
			if _, exists := channelBackups[channelID]; exists {
				delete(channelBackups, channelID)
				saveChannelBackups()
				
				timeoutEmbed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: you didn't approve in time!", m.Author.ID),
				}
				
				s.ChannelMessageSendEmbed(channelID, timeoutEmbed)
			}
		}()

	case "afk":
		// AFK command: .afk [status]
		userID := m.Author.ID
		
		// Check if user is already AFK
		if existingAFK, exists := afkUsers[userID]; exists {
			// User is already AFK, remove AFK status
			delete(afkUsers, userID)
			saveAFKStatus()
			
			// Calculate duration
			duration := time.Since(existingAFK.StartTime)
			durationStr := formatDuration(duration)
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: you were afk for %s welcome back!", m.Author.ID, durationStr),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		} else {
			// User is not AFK, set AFK status
			status := "AFK"
			if len(parts) > 1 {
				// Join all parts after "afk" as the status
				status = strings.Join(parts[1:], " ")
			}
			
			afkUsers[userID] = &AFKStatus{
				UserID:    userID,
				Status:    status,
				StartTime: time.Now(),
			}
			saveAFKStatus()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitezzz:1426615826529914940> <@%s>: you're now afk with the status: **`%s`**", m.Author.ID, status),
			}
			
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}

	case "restore":
		// Restore command: .restore @user
		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.restore @user`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Extract user ID from mention, ID, or username
		userID, username := extractUserID(s, m.GuildID, parts[1])
		log.Printf("RESTORE DEBUG: Extracted userID='%s', username='%s' from input='%s'", userID, username, parts[1])
		if userID == "" {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Please mention a user to restore", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Check if user is in the server
		member, err := s.GuildMember(m.GuildID, userID)
		if err != nil {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: User is not in this server", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		// Check if we have backup data for this user
		backupKey := fmt.Sprintf("%s_%s", userID, m.GuildID)
		log.Printf("RESTORE DEBUG: Looking for backup with key: %s", backupKey)
		log.Printf("RESTORE DEBUG: Available backup keys: %v", func() []string {
			keys := make([]string, 0, len(userBackups))
			for k := range userBackups {
				keys = append(keys, k)
			}
			return keys
		}())
		log.Printf("RESTORE DEBUG: Total backups: %d", len(userBackups))
		
		// First try the current guild
		if backup, exists := userBackups[backupKey]; exists {
			log.Printf("Found backup for user %s: %+v", userID, backup)
			// Check if backup is not too old (within 30 days)
			if time.Since(backup.Timestamp) < 30*24*time.Hour {
				// Restore user's roles
				if len(backup.Roles) > 0 {
					log.Printf("Restoring %d roles for user %s: %v", len(backup.Roles), userID, backup.Roles)
					// Filter out @everyone role and invalid roles
					var validRoles []string
					for _, roleID := range backup.Roles {
						if roleID != m.GuildID { // Skip @everyone role
							// Check if role still exists
							if _, err := s.State.Role(m.GuildID, roleID); err == nil {
								validRoles = append(validRoles, roleID)
								log.Printf("Role %s is valid, adding to restore list", roleID)
							} else {
								log.Printf("Role %s no longer exists, skipping", roleID)
							}
						}
					}
					
					log.Printf("Valid roles to restore: %v", validRoles)
					if len(validRoles) > 0 {
						// Add each role individually with CPU-optimized parallel processing
						numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
						if numWorkers > len(validRoles) {
							numWorkers = len(validRoles)
						}
						
						roleChan := make(chan string, len(validRoles))
						var wg sync.WaitGroup
						var mu sync.Mutex
						successCount := 0
						
						// Start workers
						for i := 0; i < numWorkers; i++ {
							wg.Add(1)
							go func(workerID int) {
								defer wg.Done()
								for roleID := range roleChan {
									err := s.GuildMemberRoleAdd(m.GuildID, userID, roleID)
									if err != nil {
										log.Printf("Worker %d: Error adding role %s to user %s: %v", workerID, roleID, userID, err)
									} else {
										mu.Lock()
										successCount++
										mu.Unlock()
										log.Printf("Worker %d: Successfully added role %s to user %s", workerID, roleID, userID)
									}
								}
							}(i)
						}
						
						// Send roles to workers
						for _, roleID := range validRoles {
							roleChan <- roleID
						}
						close(roleChan)
						wg.Wait()
						
						if successCount > 0 {
							log.Printf("Successfully restored %d out of %d roles for user %s", successCount, len(validRoles), userID)
						} else {
							log.Printf("Failed to restore any roles for user %s", userID)
							embed := &discordgo.MessageEmbed{
								Color:       0x2B2D31,
								Description: fmt.Sprintf("<:whitex:1423784975471214777> <@%s>: Failed to restore any roles", m.Author.ID),
							}
							msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
							if err == nil {
								addBotMessage(m.ChannelID, msg.ID)
							}
							return
						}
					} else {
						log.Printf("No valid roles to restore for user %s", userID)
					}
				} else {
					log.Printf("No roles in backup for user %s", userID)
				}
				
				// Restore nickname if it exists
				if backup.Nickname != "" {
					err := s.GuildMemberNickname(m.GuildID, userID, backup.Nickname)
					if err != nil {
						log.Printf("Error restoring nickname for %s: %v", member.User.Username, err)
					} else {
						log.Printf("Successfully restored nickname '%s' for user %s", backup.Nickname, userID)
					}
				}
				
				// Remove from backup after restoration
				delete(userBackups, backupKey)
				saveUserBackups()
				
				// Get the target user's username for the success message
				targetUser, err := s.User(userID)
				targetUsername := "Unknown User"
				if err == nil && targetUser != nil {
					targetUsername = targetUser.Username
				}
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Successfully restored %s's roles and permissions", m.Author.ID, targetUsername),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				
			} else {
				// Remove old backup
				delete(userBackups, backupKey)
				saveUserBackups()
				
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: No backup found for %s (backup expired)", m.Author.ID, member.User.Username),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
			}
		} else {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: No backup found for %s", m.Author.ID, member.User.Username),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}


	case "blacklist":
		// Blacklist command: .blacklist add/remove/list <role_name>
		// Check if user is server owner or antinuke owner
		if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
			sendPermissionError(s, m.ChannelID, m.Author.ID)
			return
		}
		
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.blacklist add/remove/list <role_name>`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}
		
		if parts[1] == "add" && len(parts) >= 3 {
			// Add role to blacklist
			roleName := strings.Join(parts[2:], " ")
			
			// Initialize blacklist for this guild if not exists
			if roleBlacklist[m.GuildID] == nil {
				roleBlacklist[m.GuildID] = make([]string, 0)
			}
			
			// Check if role is already blacklisted
			alreadyBlacklisted := false
			for _, blacklistedRole := range roleBlacklist[m.GuildID] {
				if strings.EqualFold(blacklistedRole, roleName) {
					alreadyBlacklisted = true
					break
				}
			}
			
			if alreadyBlacklisted {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role '%s' is already blacklisted", m.Author.ID, roleName),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Add to blacklist
			roleBlacklist[m.GuildID] = append(roleBlacklist[m.GuildID], roleName)
			saveRoleBlacklist()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role '%s' has been added to the blacklist", m.Author.ID, roleName),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "remove" && len(parts) >= 3 {
			// Remove role from blacklist
			roleName := strings.Join(parts[2:], " ")
			
			// Check if role is blacklisted
			found := false
			var newBlacklist []string
			for _, blacklistedRole := range roleBlacklist[m.GuildID] {
				if !strings.EqualFold(blacklistedRole, roleName) {
					newBlacklist = append(newBlacklist, blacklistedRole)
				} else {
					found = true
				}
			}
			
			if !found {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Role '%s' is not blacklisted", m.Author.ID, roleName),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Update blacklist
			roleBlacklist[m.GuildID] = newBlacklist
			saveRoleBlacklist()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Role '%s' has been removed from the blacklist", m.Author.ID, roleName),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "list" {
			// List blacklisted roles with pagination
			blacklistedRoles := roleBlacklist[m.GuildID]
			if len(blacklistedRoles) == 0 {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: No roles are currently blacklisted", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Create pagination
			itemsPerPage := 10
			totalPages := (len(blacklistedRoles) + itemsPerPage - 1) / itemsPerPage
			
			// Get current page (default to 1)
			page := 1
			if len(parts) > 2 {
				if p, err := strconv.Atoi(parts[2]); err == nil && p > 0 && p <= totalPages {
					page = p
				}
			}
			
			// Calculate start and end indices
			start := (page - 1) * itemsPerPage
			end := start + itemsPerPage
			if end > len(blacklistedRoles) {
				end = len(blacklistedRoles)
			}
			
			// Create embed
			var description strings.Builder
			for i, roleName := range blacklistedRoles[start:end] {
				// Try to get the actual role to show proper mention
				roles, err := s.GuildRoles(m.GuildID)
				var displayText string
				if err == nil {
					// Look for the role by name to get the proper mention
					for _, role := range roles {
						if strings.EqualFold(role.Name, roleName) {
							displayText = fmt.Sprintf("<@&%s>", role.ID)
							break
						}
					}
				}
				// Fallback to role name if not found
				if displayText == "" {
					displayText = roleName
				}
				description.WriteString(fmt.Sprintf("**`%d`** : %s\n", start+i+1, displayText))
			}
			
			// Create title with proper singular/plural grammar
			title := fmt.Sprintf("%d blacklisted role", len(blacklistedRoles))
			if len(blacklistedRoles) != 1 {
				title += "s"
			}
			
			embed := &discordgo.MessageEmbed{
				Title:       title,
				Description: description.String(),
				Color:       0x2B2D31,
				Author: &discordgo.MessageEmbedAuthor{
					Name:    m.Author.Username,
					IconURL: m.Author.AvatarURL(""),
				},
				Footer: &discordgo.MessageEmbedFooter{
					Text: fmt.Sprintf("Page %d/%d", page, totalPages),
				},
			}
			
			// Create message with buttons if there are multiple pages
			var components []discordgo.MessageComponent
			if totalPages > 1 {
				components = []discordgo.MessageComponent{
					discordgo.ActionsRow{
						Components: []discordgo.MessageComponent{
							discordgo.Button{
								Label:    "",
								Style:    discordgo.SecondaryButton,
								CustomID: fmt.Sprintf("blacklist_prev_%d_%s", page, m.Author.ID),
								Emoji: discordgo.ComponentEmoji{
									Name: "⬅️",
								},
								Disabled: page <= 1,
							},
							discordgo.Button{
								Label:    "",
								Style:    discordgo.SecondaryButton,
								CustomID: fmt.Sprintf("blacklist_next_%d_%s", page, m.Author.ID),
								Emoji: discordgo.ComponentEmoji{
									Name: "➡️",
								},
								Disabled: page >= totalPages,
							},
						},
					},
				}
			}
			
			msg := &discordgo.MessageSend{
				Embeds:     []*discordgo.MessageEmbed{embed},
				Components: components,
			}
			sentMsg, err := s.ChannelMessageSendComplex(m.ChannelID, msg)
			if err == nil {
				addBotMessage(m.ChannelID, sentMsg.ID)
			}
			
		} else {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.blacklist add/remove/list <role_name>`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}

	case "vc", "voicemaster":
		// VC command: .vc/.voicemaster setup/lock/unlock/transfer/ban/reset/limit/kick
		if len(parts) < 2 {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.vc setup` or `.vc lock/unlock/transfer/ban/reset/limit/kick`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			return
		}

		if parts[1] == "setup" {
			// VC setup command: .vc setup
			// Check if user is server owner or antinuke owner
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}

			// Create main "Voice Channels" category for generator channels
			mainCategory, err := s.GuildChannelCreate(m.GuildID, "Voice Channels", discordgo.ChannelTypeGuildCategory)
			if err != nil {
				log.Printf("Error creating main category: %v", err)
				return
			}

			// Create "Join to Create" channel (public generator)
			publicChannel, err := s.GuildChannelCreateComplex(m.GuildID, discordgo.GuildChannelCreateData{
				Name:     "Join to Create",
				Type:     discordgo.ChannelTypeGuildVoice,
				ParentID: mainCategory.ID,
			})
			if err != nil {
				log.Printf("Error creating public channel: %v", err)
				return
			}

			// Create "Join to Create 2" channel (private generator)
			lockedChannel, err := s.GuildChannelCreateComplex(m.GuildID, discordgo.GuildChannelCreateData{
				Name:     "Join to Create 2",
				Type:     discordgo.ChannelTypeGuildVoice,
				ParentID: mainCategory.ID,
			})
			if err != nil {
				log.Printf("Error creating locked channel: %v", err)
				return
			}

			// Save settings
			vcSettings[m.GuildID] = &VCSettings{
				Enabled:          true,
				PublicChannelID:  publicChannel.ID,
				LockedChannelID:  lockedChannel.ID,
				PublicCategoryID: "",  // Will be created dynamically
				LockedCategoryID: "", // Will be created dynamically
			}
			saveVCSettings()

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel system setup complete!\n\n**Public:** <#%s>\n**Locked:** <#%s>", m.Author.ID, publicChannel.ID, lockedChannel.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "lock" {
			// VC lock command: .vc lock
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Lock the channel
			vcChannel.IsLocked = true
			vcChannels[userVC.ID] = vcChannel
			saveVCChannels()

			// Update channel permissions to lock it
			overwrites := []*discordgo.PermissionOverwrite{
				{
					ID:    m.GuildID, // @everyone role
					Type:  discordgo.PermissionOverwriteTypeRole,
					Deny: discordgo.PermissionVoiceConnect,
				},
			}

			// Allow the owner to connect
			overwrites = append(overwrites, &discordgo.PermissionOverwrite{
				ID:    m.Author.ID,
				Type:  discordgo.PermissionOverwriteTypeMember,
				Allow: discordgo.PermissionVoiceConnect,
			})

			// Allow banned users to connect (they're already in)
			for _, bannedUserID := range vcChannel.BannedUsers {
				overwrites = append(overwrites, &discordgo.PermissionOverwrite{
					ID:    bannedUserID,
					Type:  discordgo.PermissionOverwriteTypeMember,
					Allow: discordgo.PermissionVoiceConnect,
				})
			}

			s.ChannelEditComplex(userVC.ID, &discordgo.ChannelEdit{
				PermissionOverwrites: overwrites,
			})

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel locked! Only you and current members can join", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "unlock" {
			// VC unlock command: .vc unlock
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Unlock the channel
			vcChannel.IsLocked = false
			vcChannels[userVC.ID] = vcChannel
			saveVCChannels()

			// Reset channel permissions to allow everyone to connect
			overwrites := []*discordgo.PermissionOverwrite{
				{
					ID:    m.GuildID, // @everyone role
					Type:  discordgo.PermissionOverwriteTypeRole,
					Allow: discordgo.PermissionVoiceConnect,
				},
			}

			// Deny banned users from connecting
			for _, bannedUserID := range vcChannel.BannedUsers {
				overwrites = append(overwrites, &discordgo.PermissionOverwrite{
					ID:    bannedUserID,
					Type:  discordgo.PermissionOverwriteTypeMember,
					Deny:  discordgo.PermissionVoiceConnect,
				})
			}

			s.ChannelEditComplex(userVC.ID, &discordgo.ChannelEdit{
				PermissionOverwrites: overwrites,
			})

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel unlocked! Everyone can join now", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "transfer" && len(parts) >= 3 {
			// VC transfer command: .vc transfer @user
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Extract target user ID
			targetUserID, _ := extractUserID(s, m.GuildID, parts[2])
			if targetUserID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Could not find user", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Transfer ownership
			vcChannel.OwnerID = targetUserID
			vcChannels[userVC.ID] = vcChannel
			saveVCChannels()

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel ownership transferred to <@%s>", m.Author.ID, targetUserID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "ban" && len(parts) >= 3 {
			// VC ban command: .vc ban @user
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Extract target user ID
			targetUserID, _ := extractUserID(s, m.GuildID, parts[2])
			if targetUserID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Could not find user", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is already banned
			for _, bannedUserID := range vcChannel.BannedUsers {
				if bannedUserID == targetUserID {
					embed := &discordgo.MessageEmbed{
						Color:       0x2B2D31,
						Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: <@%s> is already banned from this voice channel", m.Author.ID, targetUserID),
					}
					msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
					if err == nil {
						addBotMessage(m.ChannelID, msg.ID)
					}
					return
				}
			}

			// Ban the user
			vcChannel.BannedUsers = append(vcChannel.BannedUsers, targetUserID)
			vcChannels[userVC.ID] = vcChannel
			saveVCChannels()

			// Update channel permissions to deny the banned user
			overwrites := []*discordgo.PermissionOverwrite{
				{
					ID:    targetUserID,
					Type:  discordgo.PermissionOverwriteTypeMember,
					Deny:  discordgo.PermissionVoiceConnect,
				},
			}

			s.ChannelEditComplex(userVC.ID, &discordgo.ChannelEdit{
				PermissionOverwrites: overwrites,
			})

			// Kick the user if they're in the channel
			s.GuildMemberMove(m.GuildID, targetUserID, nil)

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> has been banned from this voice channel", m.Author.ID, targetUserID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "limit" && len(parts) >= 3 {
			// VC limit command: .vc limit <number>
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Parse limit
			limit, err := strconv.Atoi(parts[2])
			if err != nil || limit < 0 || limit > 100 {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Limit must be between 0 and 100", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Set the limit
			vcChannel.UserLimit = limit
			vcChannels[userVC.ID] = vcChannel
			saveVCChannels()

			// Update channel
			s.ChannelEditComplex(userVC.ID, &discordgo.ChannelEdit{
				UserLimit: limit,
			})

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel limit set to %d", m.Author.ID, limit),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "kick" && len(parts) >= 3 {
			// VC kick command: .vc kick @user
			// Check if user is in a VC
			member, err := s.GuildMember(m.GuildID, m.Author.ID)
			if err != nil || member == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Find the voice channel the user is in
			var userVC *discordgo.Channel
			member, err = s.GuildMember(m.GuildID, m.Author.ID)
			if err == nil && member != nil {
				// Get all voice states for this guild
				guild, err := s.Guild(m.GuildID)
				if err == nil {
					for _, vs := range guild.VoiceStates {
						if vs.UserID == m.Author.ID {
							userVC, err = s.Channel(vs.ChannelID)
							if err != nil {
								continue
							}
							break
						}
					}
				}
			}

			if userVC == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You must be in a voice channel to use this command", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if this is a user-created VC
			vcChannel, exists := vcChannels[userVC.ID]
			if !exists {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: This is not a user-created voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Check if user is the owner
			if vcChannel.OwnerID != m.Author.ID {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: You are not the owner of this voice channel", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Extract target user ID
			targetUserID, _ := extractUserID(s, m.GuildID, parts[2])
			if targetUserID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Could not find user", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}

			// Kick the user
			s.GuildMemberMove(m.GuildID, targetUserID, nil)

			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: <@%s> has been kicked from the voice channel", m.Author.ID, targetUserID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}

		} else if parts[1] == "reset" {
			// VC reset command: .vc reset
			// Check if user is server owner or antinuke owner
			if !isServerOwner(s, m.GuildID, m.Author.ID) && !isAntinukeOwner(s, m.GuildID, m.Author.ID) {
				sendPermissionError(s, m.ChannelID, m.Author.ID)
				return
			}
			
			// Get VC settings
			settings, exists := vcSettings[m.GuildID]
			if !exists || !settings.Enabled {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Voice channel system is not set up", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Delete all user-created voice channels
			channelsToDelete := make([]string, 0)
			for channelID, vcChannel := range vcChannels {
				if vcChannel.GuildID == m.GuildID {
					channelsToDelete = append(channelsToDelete, channelID)
				}
			}
			
			// Delete the channels
			for _, channelID := range channelsToDelete {
				s.ChannelDelete(channelID)
				delete(vcChannels, channelID)
			}
			saveVCChannels()
			
			// Delete categories if they exist
			if settings.PublicCategoryID != "" {
				s.ChannelDelete(settings.PublicCategoryID)
			}
			if settings.LockedCategoryID != "" {
				s.ChannelDelete(settings.LockedCategoryID)
			}
			
			// Delete the main "Voice Channels" category (contains generators)
			// This will be recreated on next .vc setup
			guild, err := s.Guild(m.GuildID)
			if err == nil {
				for _, channel := range guild.Channels {
					if channel.Type == discordgo.ChannelTypeGuildCategory && channel.Name == "Voice Channels" {
						s.ChannelDelete(channel.ID)
						break
					}
				}
			}
			
			// Reset settings
			vcSettings[m.GuildID] = &VCSettings{
				Enabled:          true,
				PublicChannelID:  settings.PublicChannelID,
				LockedChannelID:  settings.LockedChannelID,
				PublicCategoryID: "",
				LockedCategoryID: "",
			}
			saveVCSettings()
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: Voice channel system has been reset! All user-created channels and categories have been deleted.", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else if parts[1] == "track" && len(parts) >= 3 {
			// VC track command: .vc track @user
			// Extract user ID from mention, ID, or username
			targetUserID, targetUsername := extractUserID(s, m.GuildID, parts[2])
			if targetUserID == "" {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: User not found", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Get guild to check voice states
			guild, err := s.Guild(m.GuildID)
			if err != nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Error getting guild information", m.Author.ID),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Find the user's voice channel
			var voiceChannel *discordgo.Channel
			for _, vs := range guild.VoiceStates {
				if vs.UserID == targetUserID {
					voiceChannel, err = s.Channel(vs.ChannelID)
					if err != nil {
						continue
					}
					break
				}
			}
			
			if voiceChannel == nil {
				embed := &discordgo.MessageEmbed{
					Color:       0x2B2D31,
					Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: %s is not in a voice channel", m.Author.ID, targetUsername),
				}
				msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
				if err == nil {
					addBotMessage(m.ChannelID, msg.ID)
				}
				return
			}
			
			// Check if it's a user-created channel
			vcChannel, exists := vcChannels[voiceChannel.ID]
			var channelInfo string
			if exists {
				// It's a user-created channel
				channelInfo = fmt.Sprintf("**%s** (User-created channel)", voiceChannel.Name)
				if vcChannel.IsLocked {
					channelInfo += " 🔒"
				}
			} else {
				// It's a regular server channel
				channelInfo = fmt.Sprintf("**%s** (Server channel)", voiceChannel.Name)
			}
			
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:checkwhite:1423784977149198376> <@%s>: %s is in %s", m.Author.ID, targetUsername, channelInfo),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
			
		} else {
			embed := &discordgo.MessageEmbed{
				Color:       0x2B2D31,
				Description: fmt.Sprintf("<:whitewarning:1423815346095128668> <@%s>: Usage: `.vc setup` or `.vc lock/unlock/transfer/ban/reset/limit/kick/track @user`", m.Author.ID),
			}
			msg, err := s.ChannelMessageSendEmbed(m.ChannelID, embed)
			if err == nil {
				addBotMessage(m.ChannelID, msg.ID)
			}
		}
	}
}

// interactionHandler handles button interactions only
func interactionHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type == discordgo.InteractionMessageComponent {
		handleButtonClick(s, i)
	}
}

// handleRolesPagination handles roles pagination button clicks
func handleRolesPagination(s *discordgo.Session, i *discordgo.InteractionCreate) {
	customID := i.MessageComponentData().CustomID
	
	// Parse the custom ID to get direction and page
	parts := strings.Split(customID, "_")
	if len(parts) != 3 {
		return
	}
	
	direction := parts[1] // "prev" or "next"
	currentPage, err := strconv.Atoi(parts[2])
	if err != nil {
		return
	}
	
	// Get guild roles
	guild, err := s.Guild(i.GuildID)
	if err != nil {
		return
	}
	
	roles := guild.Roles
	if len(roles) == 0 {
		return
	}
	
	// Sort roles by position (highest first)
	sort.Slice(roles, func(i, j int) bool {
		return roles[i].Position > roles[j].Position
	})
	
	// Calculate pagination
	rolesPerPage := 10
	totalPages := (len(roles) + rolesPerPage - 1) / rolesPerPage
	
	// Determine new page
	var newPage int
	if direction == "prev" {
		newPage = currentPage - 1
	} else {
		newPage = currentPage + 1
	}
	
	// Clamp page to valid range
	if newPage < 1 {
		newPage = 1
	}
	if newPage > totalPages {
		newPage = totalPages
	}
	
	// Calculate start index for current page
	startIndex := (newPage - 1) * rolesPerPage
	endIndex := startIndex + rolesPerPage
	if endIndex > len(roles) {
		endIndex = len(roles)
	}
	
	// Build role list for current page
	var roleList strings.Builder
	for i := startIndex; i < endIndex; i++ {
		roleList.WriteString(fmt.Sprintf("`%d` : <@&%s>\n", i+1, roles[i].ID))
	}
	
	// Get user info for the embed
	user, err := s.User(i.Member.User.ID)
	if err != nil {
		// Fallback to member user if direct user fetch fails
		user = i.Member.User
	}
	
	// Get user avatar URL
	avatarURL := user.AvatarURL("128")
	if avatarURL == "" {
		// Use Discord's default avatar URL
		discriminator, _ := strconv.Atoi(user.Discriminator)
		avatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
	}
	
	// Create embed
	embed := &discordgo.MessageEmbed{
		Color:       0x2B2D31,
		Author: &discordgo.MessageEmbedAuthor{
			Name:    user.Username,
			IconURL: avatarURL,
		},
		Title:       fmt.Sprintf("%d roles in %s", len(roles), guild.Name),
		Description: roleList.String(),
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("page %d/%d", newPage, totalPages),
		},
	}
	
	// Create pagination buttons
	components := []discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					Style:    discordgo.SecondaryButton,
					CustomID: fmt.Sprintf("roles_prev_%d", newPage),
					Emoji: discordgo.ComponentEmoji{
						Name: "arrowleftwhite",
						ID:   "1423839259411874023",
					},
					Disabled: false, // Never disabled
				},
				discordgo.Button{
					Style:    discordgo.SecondaryButton,
					CustomID: fmt.Sprintf("roles_next_%d", newPage),
					Emoji: discordgo.ComponentEmoji{
						Name: "arrowrightwhite",
						ID:   "1423839256773922947",
					},
					Disabled: false, // Never disabled
				},
			},
		},
	}
	
	// Update the message
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	})
}

// handleInrolePagination handles inrole pagination button clicks
func handleInrolePagination(s *discordgo.Session, i *discordgo.InteractionCreate) {
	customID := i.MessageComponentData().CustomID
	
	// Parse the custom ID to get direction, roleID, page, and original user ID
	// Format: inrole_prev_roleID_page_originalUserID or inrole_next_roleID_page_originalUserID
	parts := strings.Split(customID, "_")
	if len(parts) != 5 {
		return
	}
	
	direction := parts[1] // "prev" or "next"
	roleID := parts[2]   // role ID
	currentPage, err := strconv.Atoi(parts[3])
	if err != nil {
		return
	}
	originalUserID := parts[4] // original command user ID
	
	// Get all members with this role
	members, err := s.GuildMembers(i.GuildID, "", 1000)
	if err != nil {
		return
	}
	
	// Filter members who have this role
	var membersWithRole []*discordgo.Member
	for _, member := range members {
		for _, memberRoleID := range member.Roles {
			if memberRoleID == roleID {
				membersWithRole = append(membersWithRole, member)
				break
			}
		}
	}
	
	if len(membersWithRole) == 0 {
		return
	}
	
	// Calculate pagination
	itemsPerPage := 10
	totalPages := (len(membersWithRole) + itemsPerPage - 1) / itemsPerPage
	
	// Determine new page
	var newPage int
	if direction == "prev" {
		newPage = currentPage - 1
	} else {
		newPage = currentPage + 1
	}
	
	// Clamp page to valid range
	if newPage < 1 {
		newPage = 1
	}
	if newPage > totalPages {
		newPage = totalPages
	}
	
	// Calculate start and end indices
	start := (newPage - 1) * itemsPerPage
	end := start + itemsPerPage
	if end > len(membersWithRole) {
		end = len(membersWithRole)
	}
	
	// Create embed
	var description strings.Builder
	for i, member := range membersWithRole[start:end] {
		description.WriteString(fmt.Sprintf("**`%d`** : <@%s>\n", start+i+1, member.User.ID))
	}
	
	// Get original user info for the embed
	user, err := s.User(originalUserID)
	if err != nil {
		// Fallback: try to get from guild members
		members, err := s.GuildMembers(i.GuildID, "", 1000)
		if err == nil {
			for _, member := range members {
				if member.User.ID == originalUserID {
					user = member.User
					break
				}
			}
		}
		// If still not found, use a default
		if user == nil {
			user = &discordgo.User{ID: originalUserID, Username: "Unknown User"}
		}
	}
	
	// Get user avatar URL
	avatarURL := user.AvatarURL("")
	if avatarURL == "" {
		// Use Discord's default avatar URL
		discriminator, _ := strconv.Atoi(user.Discriminator)
		avatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
	}
	
	// Get the role name for the title
	var roleName string
	guildRoles, err := s.GuildRoles(i.GuildID)
	if err == nil {
		for _, r := range guildRoles {
			if r.ID == roleID {
				roleName = r.Name
				break
			}
		}
	}
	if roleName == "" { // Fallback if name not found or error
		roleName = "<@&" + roleID + ">" // Use the mention as a fallback
	}
	
		embed := &discordgo.MessageEmbed{
			Title:       fmt.Sprintf("%d people in %s", len(membersWithRole), roleName),
			Description: description.String(),
			Color:       0x2B2D31,
			Author: &discordgo.MessageEmbedAuthor{
				Name:    user.Username,
				IconURL: avatarURL,
			},
			Footer: &discordgo.MessageEmbedFooter{
				Text: fmt.Sprintf("Page %d/%d", newPage, totalPages),
			},
		}
	
	// Create message with buttons if there are multiple pages
	var components []discordgo.MessageComponent
	if totalPages > 1 {
		components = []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    "",
						Style:    discordgo.SecondaryButton,
						CustomID: fmt.Sprintf("inrole_prev_%s_%d_%s", roleID, newPage, originalUserID),
						Emoji:    discordgo.ComponentEmoji{Name: "arrowleftwhite", ID: "1423839259411874023"},
					},
					discordgo.Button{
						Label:    "",
						Style:    discordgo.SecondaryButton,
						CustomID: fmt.Sprintf("inrole_next_%s_%d_%s", roleID, newPage, originalUserID),
						Emoji:    discordgo.ComponentEmoji{Name: "arrowrightwhite", ID: "1423839256773922947"},
					},
				},
			},
		}
	}
	
	// Update the message
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	})
}

// handleBlacklistPagination handles blacklist pagination button clicks
func handleBlacklistPagination(s *discordgo.Session, i *discordgo.InteractionCreate) {
	customID := i.MessageComponentData().CustomID
	
	// Parse the custom ID to get direction, page, and original user ID
	// Format: blacklist_prev_page_originalUserID or blacklist_next_page_originalUserID
	parts := strings.Split(customID, "_")
	if len(parts) != 4 {
		return
	}
	
	direction := parts[1] // "prev" or "next"
	currentPage, err := strconv.Atoi(parts[2])
	if err != nil {
		return
	}
	originalUserID := parts[3] // original command user ID
	
	// Get blacklisted roles for this guild
	blacklistedRoles := roleBlacklist[i.GuildID]
	if len(blacklistedRoles) == 0 {
		return
	}
	
	// Calculate pagination
	itemsPerPage := 10
	totalPages := (len(blacklistedRoles) + itemsPerPage - 1) / itemsPerPage
	
	// Determine new page
	var newPage int
	if direction == "prev" {
		newPage = currentPage - 1
	} else {
		newPage = currentPage + 1
	}
	
	// Clamp page to valid range
	if newPage < 1 {
		newPage = 1
	}
	if newPage > totalPages {
		newPage = totalPages
	}
	
	// Calculate start and end indices
	start := (newPage - 1) * itemsPerPage
	end := start + itemsPerPage
	if end > len(blacklistedRoles) {
		end = len(blacklistedRoles)
	}
	
	// Create embed
	var description strings.Builder
	for idx, roleName := range blacklistedRoles[start:end] {
		// Try to get the actual role to show proper mention
		roles, err := s.GuildRoles(i.GuildID)
		var displayText string
		if err == nil {
			// Look for the role by name to get the proper mention
			for _, role := range roles {
				if strings.EqualFold(role.Name, roleName) {
					displayText = fmt.Sprintf("<@&%s>", role.ID)
					break
				}
			}
		}
		// Fallback to role name if not found
		if displayText == "" {
			displayText = roleName
		}
		description.WriteString(fmt.Sprintf("**`%d`** : %s\n", start+idx+1, displayText))
	}
	
	// Get original user info for the embed
	user, err := s.User(originalUserID)
	if err != nil {
		// Fallback: try to get from guild members
		members, err := s.GuildMembers(i.GuildID, "", 1000)
		if err == nil {
			for _, member := range members {
				if member.User.ID == originalUserID {
					user = member.User
					break
				}
			}
		}
		// If still not found, use a default
		if user == nil {
			user = &discordgo.User{ID: originalUserID, Username: "Unknown User"}
		}
	}
	
	// Get user avatar URL
	avatarURL := user.AvatarURL("")
	if avatarURL == "" {
		// Use Discord's default avatar URL
		discriminator, _ := strconv.Atoi(user.Discriminator)
		avatarURL = fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", discriminator%5)
	}
	
	// Create title with proper singular/plural grammar
	title := fmt.Sprintf("%d blacklisted role", len(blacklistedRoles))
	if len(blacklistedRoles) != 1 {
		title += "s"
	}
	
	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: description.String(),
		Color:       0x2B2D31,
		Author: &discordgo.MessageEmbedAuthor{
			Name:    user.Username,
			IconURL: avatarURL,
		},
		Footer: &discordgo.MessageEmbedFooter{
			Text: fmt.Sprintf("Page %d/%d", newPage, totalPages),
		},
	}
	
	// Create message with buttons if there are multiple pages
	var components []discordgo.MessageComponent
	if totalPages > 1 {
		components = []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label:    "",
						Style:    discordgo.SecondaryButton,
						CustomID: fmt.Sprintf("blacklist_prev_%d_%s", newPage, originalUserID),
						Emoji: discordgo.ComponentEmoji{
							Name: "⬅️",
						},
						Disabled: newPage <= 1,
					},
					discordgo.Button{
						Label:    "",
						Style:    discordgo.SecondaryButton,
						CustomID: fmt.Sprintf("blacklist_next_%d_%s", newPage, originalUserID),
						Emoji: discordgo.ComponentEmoji{
							Name: "➡️",
						},
						Disabled: newPage >= totalPages,
					},
				},
			},
		}
	}
	
	// Update the message
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: components,
		},
	})
}

// handleButtonClick handles button click interactions
func handleButtonClick(s *discordgo.Session, i *discordgo.InteractionCreate) {
	customID := i.MessageComponentData().CustomID

	if strings.HasPrefix(customID, "roles_") {
		// Handle roles pagination
		handleRolesPagination(s, i)
	} else if strings.HasPrefix(customID, "inrole_") {
		// Handle inrole pagination
		handleInrolePagination(s, i)
	} else if strings.HasPrefix(customID, "blacklist_") {
		// Handle blacklist pagination
		handleBlacklistPagination(s, i)
	} else if strings.HasPrefix(customID, "nuke_approve") {
		// Check if user is server owner, antinuke owner, or antinuke admin
		if !isServerOwner(s, i.GuildID, i.Member.User.ID) && !isAntinukeOwner(s, i.GuildID, i.Member.User.ID) && !isAntinukeAdmin(s, i.GuildID, i.Member.User.ID) {
			// User doesn't have permission, ignore the button click
			return
		}
		
		// Extract channel ID from custom_id
		channelID := strings.TrimPrefix(customID, "nuke_approve_")
		
		// Check if we have backup data
		if backup, exists := channelBackups[channelID]; exists {
			log.Printf("Restoring channel %s with %d permission overwrites", backup.Name, len(backup.PermissionOverwrites))
			
			// Create new channel with basic settings first
			channelData := discordgo.GuildChannelCreateData{
				Name:             backup.Name,
				Type:             discordgo.ChannelTypeGuildText,
				Topic:            backup.Topic,
				NSFW:             backup.NSFW,
				RateLimitPerUser: backup.RateLimitPerUser,
				ParentID:         backup.ParentID, // Restore category
			}
			
			channel, err := s.GuildChannelCreateComplex(i.GuildID, channelData)
			if err != nil {
				log.Printf("Error creating channel: %v", err)
				return
			}
			log.Printf("Created new channel %s with ID %s", channel.Name, channel.ID)

			// Apply permission overwrites after channel creation
			if len(backup.PermissionOverwrites) > 0 {
				log.Printf("Applying %d permission overwrites to channel %s", len(backup.PermissionOverwrites), channel.ID)
				_, err = s.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{
					PermissionOverwrites: backup.PermissionOverwrites,
				})
				if err != nil {
					log.Printf("Error applying permission overwrites: %v", err)
					// Continue even if permission overwrites fail
				} else {
					log.Printf("Successfully applied permission overwrites to channel %s", channel.ID)
				}
			}

			// Set the channel position to match the original
			_, err = s.ChannelEditComplex(channel.ID, &discordgo.ChannelEdit{
				Position: backup.Position,
			})
			if err != nil {
				log.Printf("Error setting channel position: %v", err)
			} else {
				log.Printf("Successfully set channel position to %d", backup.Position)
			}

			// Delete the old channel
			_, err = s.ChannelDelete(channelID)
			if err != nil {
				log.Printf("Error deleting old channel: %v", err)
				return
			}
			log.Printf("Successfully deleted old channel %s", channelID)

			// Send nuke message in new channel
			s.ChannelMessageSend(channel.ID, "ig the chat got nuked sighhhh")

			// Remove from backup
			delete(channelBackups, channelID)
			saveChannelBackups()
			log.Printf("Channel nuke completed successfully for %s", backup.Name)
		} else {
			log.Printf("No backup data found for channel %s", channelID)
		}

		// Acknowledge the interaction silently
		s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		})

	} else if strings.HasPrefix(customID, "nuke_decline") {
		// Check if user is server owner or antinuke admin
		if !isServerOwner(s, i.GuildID, i.Member.User.ID) && !isAntinukeAdmin(s, i.GuildID, i.Member.User.ID) {
			// User doesn't have permission, ignore the button click
			return
		}
		
		// Extract channel ID from custom_id
		channelID := strings.TrimPrefix(customID, "nuke_decline_")
		
		// Remove from backup
		delete(channelBackups, channelID)
		saveChannelBackups()
		
		// Acknowledge the interaction silently
		s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		})
	}
}

// handleBoostEvent handles server boost events
func handleBoostEvent(s *discordgo.Session, m *discordgo.GuildMemberUpdate) {
	// Check if boost settings exist for this guild
	settings, exists := boostSettings[m.GuildID]
	if !exists || !settings.Enabled || settings.ChannelID == "" {
		return
	}
	
	// Check if the user just boosted (premium_since changed from nil to a timestamp)
	if m.PremiumSince != nil && m.PremiumSince.After(time.Now().Add(-time.Minute)) {
		// User just boosted, send the boost message
		if settings.Message != "" {
			// Send text message
			s.ChannelMessageSend(settings.ChannelID, settings.Message)
		}
		
		if settings.Embed != nil {
			// Send embed
			s.ChannelMessageSendEmbed(settings.ChannelID, settings.Embed)
		}
	}
}

// handleMessageCreate captures message information for snipe functionality
func handleMessageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	// Check for nil author to prevent crashes
	if m.Author == nil {
		log.Printf("Message create event received with nil author, skipping")
		return
	}
	
	log.Printf("Message create event received: '%s' from %s (Bot: %v)", m.Content, m.Author.Username, m.Author.Bot)
	
	// Skip bot messages to avoid cluttering
	if m.Author.Bot {
		log.Printf("Message create: Skipping bot message from %s", m.Author.Username)
		return
	}
	
	// Extract attachment URLs
	var attachmentURLs []string
	for _, attachment := range m.Attachments {
		attachmentURLs = append(attachmentURLs, attachment.URL)
	}
	
	// Store message information for potential snipe
	msgInfo := &MessageInfo{
		Content:     m.Content,
		Author:      m.Author.Username,
		AuthorID:    m.Author.ID,
		Timestamp:   time.Now(),
		ChannelID:   m.ChannelID,
		Attachments: attachmentURLs,
	}
	
	messageInfo[m.ID] = msgInfo
	log.Printf("Message create: Stored message '%s' from %s (ID: %s) with %d attachments", m.Content, m.Author.Username, m.ID, len(attachmentURLs))
	
	// Check if message contains Discord invite links and track it
	content := strings.ToLower(m.Content)
	if strings.Contains(content, "discord.gg/") || 
	   strings.Contains(content, "discord.com/invite/") || 
	   strings.Contains(content, "discordapp.com/invite/") {
		inviteMessages[m.ChannelID] = append(inviteMessages[m.ChannelID], m.ID)
		saveInviteMessages() // Save immediately
		log.Printf("Message create: Tracked invite message '%s' from %s (ID: %s)", m.Content, m.Author.Username, m.ID)
	}
}

// handleMessageDelete handles deleted messages for snipe functionality
func handleMessageDelete(s *discordgo.Session, m *discordgo.MessageDelete) {
	log.Printf("Message delete event received for channel %s", m.ChannelID)
	log.Printf("Message delete: Raw content length=%d, content='%s'", len(m.Content), m.Content)
	
	// Try to get stored message info first
	var authorName, authorID, content string
	var attachments []string
	log.Printf("Message delete: Looking for stored message with ID: %s", m.ID)
	if storedMsg, exists := messageInfo[m.ID]; exists {
		// Use stored message info (real author and content)
		authorName = storedMsg.Author
		authorID = storedMsg.AuthorID
		content = storedMsg.Content
		attachments = storedMsg.Attachments
		log.Printf("Message delete: Using stored info - Author=%s, Content='%s', Attachments=%d", authorName, content, len(attachments))
		
		// Clean up stored message
		delete(messageInfo, m.ID)
	} else {
		log.Printf("Message delete: No stored message found for ID: %s", m.ID)
		// Fallback to Discord's provided info
		if m.Author != nil {
			authorName = m.Author.Username
			authorID = m.Author.ID
			content = m.Content
			log.Printf("Message delete: Using Discord info - Author=%s, Content='%s'", authorName, content)
		} else {
			authorName = "Unknown User"
			authorID = "unknown"
			content = m.Content
			log.Printf("Message delete: No stored info, Author is nil, using 'Unknown User', Content='%s'", content)
		}
		// Note: We can't get attachments from the delete event, so they'll be empty
	}
	
	// Store deleted message information
	deletedMsg := &DeletedMessage{
		Content:     content,
		Author:      authorName,
		AuthorID:    authorID,
		Timestamp:   time.Now(),
		ChannelID:   m.ChannelID,
		Attachments: attachments,
	}
	
	// Don't skip empty content - some deleted messages (like embeds) have empty content but are still worth capturing
	// We'll store them with a placeholder if content is empty, but only if there are no attachments
	if deletedMsg.Content == "" && len(deletedMsg.Attachments) == 0 {
		deletedMsg.Content = "[Embed/System Message]"
		log.Printf("Message delete: Content was empty and no attachments, using placeholder")
	} else if deletedMsg.Content == "" && len(deletedMsg.Attachments) > 0 {
		// If there are attachments but no text content, show a more descriptive message
		deletedMsg.Content = fmt.Sprintf("**%d attachment(s)**", len(deletedMsg.Attachments))
		log.Printf("Message delete: Content was empty but has %d attachments, using attachment count", len(deletedMsg.Attachments))
	}
	
	// Add to deleted messages for this channel
	if deletedMessages[m.ChannelID] == nil {
		deletedMessages[m.ChannelID] = make([]*DeletedMessage, 0)
	}
	
	// Keep only last 10 messages per channel
	if len(deletedMessages[m.ChannelID]) >= 10 {
		deletedMessages[m.ChannelID] = deletedMessages[m.ChannelID][1:]
	}
	
	deletedMessages[m.ChannelID] = append(deletedMessages[m.ChannelID], deletedMsg)
	
	log.Printf("Message delete: Stored message '%s' from %s", deletedMsg.Content, deletedMsg.Author)
	log.Printf("Message delete: Total deleted messages in channel %s: %d", m.ChannelID, len(deletedMessages[m.ChannelID]))
	
	// Save to file
	if err := saveDeletedMessages(); err != nil {
		log.Printf("Error saving deleted messages: %v", err)
	}
	
	// Check if we should store this message permanently (for server owners and antinuke owners)
	// Get guild info to check permissions
	guild, err := s.Guild(m.GuildID)
	if err != nil {
		log.Printf("Error getting guild info for permanent storage: %v", err)
		return
	}
	
	// Check if we should store this message permanently
	// We'll store permanently if there are any server owners or antinuke owners in the guild
	// For now, we'll store all deleted messages permanently when the feature is enabled
	shouldStorePermanently := true
	log.Printf("Permanent storage: Storing all deleted messages permanently")
	
	// If we should store permanently, save the message
	if shouldStorePermanently {
		// Get embeds from stored message info if available
		var embeds []string
		// Note: MessageInfo doesn't store embeds, so we'll leave this empty for now
		
		permanentMsg := &PermanentDeletedMessage{
			MessageID:   m.ID,
			ChannelID:   m.ChannelID,
			GuildID:     m.GuildID,
			AuthorID:    authorID,
			AuthorName:  authorName,
			Content:     content,
			Attachments: attachments,
			Embeds:      embeds,
			Timestamp:   time.Now(),
			DeletedAt:   time.Now(),
		}
		
		// Add to permanent storage
		if permanentDeletedMessages[m.GuildID] == nil {
			permanentDeletedMessages[m.GuildID] = make([]*PermanentDeletedMessage, 0)
		}
		
		permanentDeletedMessages[m.GuildID] = append(permanentDeletedMessages[m.GuildID], permanentMsg)
		
		// Save permanent messages to file
		if err := savePermanentDeletedMessages(); err != nil {
			log.Printf("Error saving permanent deleted messages: %v", err)
		}
		
		log.Printf("Message permanently stored for guild %s", m.GuildID)
	}
}

// handleGuildMemberRemove handles member removal for kick protection
func handleGuildMemberRemove(s *discordgo.Session, m *discordgo.GuildMemberRemove) {
	log.Printf("Member removed: %s (ID: %s) from guild %s", m.User.Username, m.User.ID, m.GuildID)
	
	// Always try to get the most recent member data before they left
	backupKey := fmt.Sprintf("%s_%s", m.User.ID, m.GuildID)
	
	// Try to get member data from the event or fetch it
	var member *discordgo.Member
	var err error
	
	// First try to get from the event data if available
	if m.Member != nil {
		member = m.Member
		log.Printf("Using member data from event for %s", m.User.Username)
	} else {
		// Fallback: try to fetch member data
		member, err = s.GuildMember(m.GuildID, m.User.ID)
		if err != nil {
			log.Printf("Error getting member data for %s: %v", m.User.Username, err)
		}
	}
	
	if member != nil {
		// Create comprehensive backup of user's roles and nickname
		userBackups[backupKey] = &UserBackup{
			UserID:    m.User.ID,
			GuildID:   m.GuildID,
			Roles:     member.Roles,
			Nickname:  member.Nick,
			Timestamp: time.Now(),
		}
		saveUserBackups()
		log.Printf("Backed up user data for %s in guild %s - Roles (%d): %v, Nickname: %s", m.User.Username, m.GuildID, len(member.Roles), member.Roles, member.Nick)
	} else {
		// Create minimal backup with just user info
		userBackups[backupKey] = &UserBackup{
			UserID:    m.User.ID,
			GuildID:   m.GuildID,
			Roles:     []string{}, // Empty roles
			Nickname:  "",          // Empty nickname
			Timestamp: time.Now(),
		}
		saveUserBackups()
		log.Printf("Created minimal backup for %s (no role/nickname data available)", m.User.Username)
	}
	
	// Check if antinuke is enabled for this guild
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.KickProtection {
		return
	}
	
	// Get audit log to check who kicked the member
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionMemberKick), 1)
	if err != nil {
		log.Printf("Error getting audit log for kick protection: %v", err)
		return
	}
	
	if len(auditLogs.AuditLogEntries) > 0 {
		entry := auditLogs.AuditLogEntries[0]
		// Check if the kick was recent (within last 5 seconds)
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			// Skip punishment if the user is an antinuke admin
			if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
				return
			}
			
			// Apply punishment based on settings
			switch settings.KickPunishment {
			case "kick":
				// Kick the user who performed the kick
				s.GuildMemberDeleteWithReason(m.GuildID, entry.UserID, "Antinuke: Kicked member")
			case "ban":
				// Ban the user who performed the kick
				s.GuildBanCreateWithReason(m.GuildID, entry.UserID, "Antinuke: Kicked member", 0)
			case "strip":
				// Remove all roles from the user who performed the kick with CPU-optimized parallel processing
				member, err := s.GuildMember(m.GuildID, entry.UserID)
				if err == nil && len(member.Roles) > 0 {
					numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
					if numWorkers > len(member.Roles) {
						numWorkers = len(member.Roles)
					}
					
					roleChan := make(chan string, len(member.Roles))
					var wg sync.WaitGroup
					
					// Start workers
					for i := 0; i < numWorkers; i++ {
						wg.Add(1)
						go func(workerID int) {
							defer wg.Done()
							for roleID := range roleChan {
								s.GuildMemberRoleRemove(m.GuildID, entry.UserID, roleID)
							}
						}(i)
					}
					
					// Send roles to workers
					for _, roleID := range member.Roles {
						roleChan <- roleID
					}
					close(roleChan)
					wg.Wait()
				}
			}
		}
	}
}

// handleGuildBanAdd handles ban events for ban protection
func handleGuildBanAdd(s *discordgo.Session, m *discordgo.GuildBanAdd) {
	// Check if antinuke is enabled for this guild
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.BanProtection {
		return
	}
	
	// Get audit log to check who banned the member
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionMemberBanAdd), 1)
	if err != nil {
		log.Printf("Error getting audit log for ban protection: %v", err)
		return
	}
	
	if len(auditLogs.AuditLogEntries) > 0 {
		entry := auditLogs.AuditLogEntries[0]
		// Check if the ban was recent (within last 5 seconds)
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			// Skip punishment if the user is an antinuke admin
			if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
				return
			}
			
			// Apply punishment based on settings
			switch settings.KickPunishment {
			case "kick":
				// Kick the user who performed the ban
				s.GuildMemberDeleteWithReason(m.GuildID, entry.UserID, "Antinuke: Banned member")
			case "ban":
				// Ban the user who performed the ban
				s.GuildBanCreateWithReason(m.GuildID, entry.UserID, "Antinuke: Banned member", 0)
			case "strip":
				// Remove all roles from the user who performed the ban with CPU-optimized parallel processing
				member, err := s.GuildMember(m.GuildID, entry.UserID)
				if err == nil && len(member.Roles) > 0 {
					numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
					if numWorkers > len(member.Roles) {
						numWorkers = len(member.Roles)
					}
					
					roleChan := make(chan string, len(member.Roles))
					var wg sync.WaitGroup
					
					// Start workers
					for i := 0; i < numWorkers; i++ {
						wg.Add(1)
						go func(workerID int) {
							defer wg.Done()
							for roleID := range roleChan {
								s.GuildMemberRoleRemove(m.GuildID, entry.UserID, roleID)
							}
						}(i)
					}
					
					// Send roles to workers
					for _, roleID := range member.Roles {
						roleChan <- roleID
					}
					close(roleChan)
					wg.Wait()
				}
			}
		}
	}
}

// handleGuildBanRemove handles unban events for hardban auto-reban
func handleGuildBanRemove(s *discordgo.Session, m *discordgo.GuildBanRemove) {
	// Check if user is hardbanned
	if hardbannedUsers[m.GuildID] == nil {
		return
	}
	
	// Check if the unbanned user is in the hardbanned list
	isHardbanned := false
	for _, hardbannedUserID := range hardbannedUsers[m.GuildID] {
		if hardbannedUserID == m.User.ID {
			isHardbanned = true
			break
		}
	}
	
	if !isHardbanned {
		return
	}
	
	// Auto-reban the user
	err := s.GuildBanCreateWithReason(m.GuildID, m.User.ID, "HARDBAN: Auto-rebanned (user was hardbanned)", 0)
	if err != nil {
		log.Printf("Error auto-rebanning hardbanned user %s: %v", m.User.Username, err)
	} else {
		log.Printf("Auto-rebanned hardbanned user %s in guild %s", m.User.Username, m.GuildID)
	}
}

// handleGuildUpdate handles guild updates for server protection
func handleGuildUpdate(s *discordgo.Session, m *discordgo.GuildUpdate) {
	// Check if antinuke is enabled for this guild
	settings, exists := antinukeSettings[m.ID]
	if !exists || !settings.Enabled || !settings.ServerProtection {
		return
	}
	
	// Get audit log to check who updated the guild
	auditLogs, err := s.GuildAuditLog(m.ID, "", "", int(discordgo.AuditLogActionGuildUpdate), 1)
	if err != nil {
		log.Printf("Error getting audit log for server protection: %v", err)
		return
	}
	
	if len(auditLogs.AuditLogEntries) > 0 {
		entry := auditLogs.AuditLogEntries[0]
		// Check if the update was recent (within last 5 seconds)
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			// Skip punishment if the user is an antinuke admin
			if isAntinukeAdmin(s, m.ID, entry.UserID) {
				return
			}
			
			// Apply punishment based on settings
			switch settings.KickPunishment {
			case "kick":
				// Kick the user who updated the guild
				s.GuildMemberDeleteWithReason(m.ID, entry.UserID, "Antinuke: Updated server")
			case "ban":
				// Ban the user who updated the guild
				s.GuildBanCreateWithReason(m.ID, entry.UserID, "Antinuke: Updated server", 0)
			case "strip":
				// Remove all roles from the user who updated the guild with CPU-optimized parallel processing
				member, err := s.GuildMember(m.ID, entry.UserID)
				if err == nil && len(member.Roles) > 0 {
					numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
					if numWorkers > len(member.Roles) {
						numWorkers = len(member.Roles)
					}
					
					roleChan := make(chan string, len(member.Roles))
					var wg sync.WaitGroup
					
					// Start workers
					for i := 0; i < numWorkers; i++ {
						wg.Add(1)
						go func(workerID int) {
							defer wg.Done()
							for roleID := range roleChan {
								s.GuildMemberRoleRemove(m.ID, entry.UserID, roleID)
							}
						}(i)
					}
					
					// Send roles to workers
					for _, roleID := range member.Roles {
						roleChan <- roleID
					}
					close(roleChan)
					wg.Wait()
				}
			}
		}
	}
}

// handleGuildVanityUpdate handles vanity URL updates for vanity protection
func handleGuildVanityUpdate(s *discordgo.Session, m *discordgo.GuildUpdate) {
	// Check if antinuke is enabled for this guild
	settings, exists := antinukeSettings[m.ID]
	if !exists || !settings.Enabled || !settings.VanityProtection {
		return
	}
	
	// Get audit log to check who updated the vanity URL
	auditLogs, err := s.GuildAuditLog(m.ID, "", "", int(discordgo.AuditLogActionGuildUpdate), 1)
	if err != nil {
		log.Printf("Error getting audit log for vanity protection: %v", err)
		return
	}
	
	if len(auditLogs.AuditLogEntries) > 0 {
		entry := auditLogs.AuditLogEntries[0]
		// Check if the update was recent (within last 5 seconds)
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			// Skip punishment if the user is an antinuke admin
			if isAntinukeAdmin(s, m.ID, entry.UserID) {
				return
			}
			
			// Apply punishment based on settings
			switch settings.KickPunishment {
			case "kick":
				// Kick the user who updated the vanity URL
				s.GuildMemberDeleteWithReason(m.ID, entry.UserID, "Antinuke: Updated vanity URL")
			case "ban":
				// Ban the user who updated the vanity URL
				s.GuildBanCreateWithReason(m.ID, entry.UserID, "Antinuke: Updated vanity URL", 0)
			case "strip":
				// Remove all roles from the user who updated the vanity URL with CPU-optimized parallel processing
				member, err := s.GuildMember(m.ID, entry.UserID)
				if err == nil && len(member.Roles) > 0 {
					numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
					if numWorkers > len(member.Roles) {
						numWorkers = len(member.Roles)
					}
					
					roleChan := make(chan string, len(member.Roles))
					var wg sync.WaitGroup
					
					// Start workers
					for i := 0; i < numWorkers; i++ {
						wg.Add(1)
						go func(workerID int) {
							defer wg.Done()
							for roleID := range roleChan {
								s.GuildMemberRoleRemove(m.ID, entry.UserID, roleID)
							}
						}(i)
					}
					
					// Send roles to workers
					for _, roleID := range member.Roles {
						roleChan <- roleID
					}
					close(roleChan)
					wg.Wait()
				}
			}
		}
	}
}

// savePermanentDeletedMessages saves permanent deleted messages to file
func savePermanentDeletedMessages() error {
	data, err := json.MarshalIndent(permanentDeletedMessages, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(permanentDeletedMessagesFile, data, 0644)
}

// loadPermanentDeletedMessages loads permanent deleted messages from file
func loadPermanentDeletedMessages() error {
	data, err := os.ReadFile(permanentDeletedMessagesFile)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist, create empty map
			permanentDeletedMessages = make(map[string][]*PermanentDeletedMessage)
			return nil
		}
		return err
	}
	
	// Try to parse JSON, if it fails, reset the file
	if err := json.Unmarshal(data, &permanentDeletedMessages); err != nil {
		log.Printf("Error parsing permanent deleted messages file, resetting: %v", err)
		// Reset the file by creating an empty map
		permanentDeletedMessages = make(map[string][]*PermanentDeletedMessage)
		// Save the empty map to fix the corrupted file
		savePermanentDeletedMessages()
		return nil
	}
	
	return nil
}

func main() {
	// Optimize for multi-core performance
	runtime.GOMAXPROCS(runtime.NumCPU()) // Use all available CPU cores
	log.Printf("Bot optimized for %d CPU cores", runtime.NumCPU())
	
	// Initialize global goroutine pool (CPU cores * 4 for optimal performance)
	globalPool = NewGoroutinePool(runtime.NumCPU() * 4)
	log.Printf("Initialized goroutine pool with %d workers", runtime.NumCPU()*4)
	
	// Initialize batch processor for API calls
	globalBatchProcessor = NewBatchProcessor(10, 100*time.Millisecond)
	log.Printf("Initialized batch processor with batch size 10 and 100ms delay")
	
	// Load configuration
	if err := loadConfig(); err != nil {
		log.Fatalf("Error loading configuration: %v", err)
	}

	// Create Discord session with optimizations
	s, err := discordgo.New("Bot " + config.Token)
	if err != nil {
		log.Fatalf("Invalid bot parameters: %v", err)
	}
	
	// Configure session for better performance
	s.Identify.Compress = true // Enable compression
	s.Identify.LargeThreshold = 250 // Increase large threshold
	
	// Configure HTTP client for better performance
	s.Client = &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        100,              // Maximum idle connections
			MaxIdleConnsPerHost: 10,               // Maximum idle connections per host
			IdleConnTimeout:     90 * time.Second, // Idle connection timeout
			DisableCompression:  false,            // Enable compression
		},
		Timeout: 30 * time.Second, // Request timeout
	}

	// Add event handlers
	s.AddHandler(readyHandler)
	s.AddHandler(messageHandler)
	s.AddHandler(interactionHandler)
	s.AddHandler(handleBoostEvent)
	s.AddHandler(handleMessageDelete) // Handler for deleted messages
	s.AddHandler(handleMessageCreate) // Handler for capturing message info before deletion
	s.AddHandler(handleGuildMemberRemove) // Handler for kick protection
	s.AddHandler(handleGuildBanAdd) // Handler for ban protection
	s.AddHandler(handleGuildBanRemove) // Handler for hardban auto-reban
	s.AddHandler(handleGuildUpdate) // Handler for server protection
	s.AddHandler(handleGuildVanityUpdate) // Handler for vanity protection
	s.AddHandler(handleGuildMemberAdd) // Handler for bot protection
	s.AddHandler(handleGuildRoleCreate) // Handler for role protection
	s.AddHandler(handleGuildRoleUpdate) // Handler for role protection
	s.AddHandler(handleGuildRoleDelete) // Handler for role protection
	s.AddHandler(handleGuildChannelCreate) // Handler for channel protection
	s.AddHandler(handleGuildChannelUpdate) // Handler for channel protection
	s.AddHandler(handleGuildChannelDelete) // Handler for channel protection
	s.AddHandler(handleWebhooksUpdate) // Handler for webhook protection
	s.AddHandler(handleGuildMemberAddRestore) // Handler for user restoration
	s.AddHandler(handleVoiceStateUpdate) // Handler for vc role assignment
	log.Printf("DEBUG: Voice state update handler registered")
	
	log.Printf("Event handlers registered, including message delete handler")

	// Set intents
	s.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentsGuildMembers | discordgo.IntentsMessageContent | discordgo.IntentsGuildVoiceStates

	// Open Discord session
	err = s.Open()
	if err != nil {
		log.Fatalf("Cannot open the session: %v", err)
	}
	defer s.Close()

	log.Println("Bot is now running. Press CTRL+C to exit.")
	
	// Keep the bot running
	select {}
}

// handleGuildMemberAdd handles bot protection
func handleGuildMemberAdd(s *discordgo.Session, m *discordgo.GuildMemberAdd) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.BotProtection {
		return
	}

	// Check if the added member is a bot
	if !m.User.Bot {
		return
	}

	// Get audit logs to find who added the bot
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionMemberUpdate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionMemberUpdate && entry.TargetID == m.User.ID {
				// Skip punishment if the user is an antinuke admin
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Bot protection triggered")
				
				// Remove the bot
				s.GuildMemberDeleteWithReason(m.GuildID, m.User.ID, "Antinuke: Bot protection")
				return
			}
		}
	}
}

// handleGuildRoleCreate handles role creation protection
func handleGuildRoleCreate(s *discordgo.Session, m *discordgo.GuildRoleCreate) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.RoleProtection {
		return
	}

	// Get audit logs to find who created the role
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionRoleCreate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionRoleCreate && entry.TargetID == m.Role.ID {
				// Skip punishment if the user is an antinuke admin or owner
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) || isAntinukeOwner(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Role protection triggered")
				
				// Delete the role
				s.GuildRoleDelete(m.GuildID, m.Role.ID)
				return
			}
		}
	}
}

// handleGuildRoleUpdate handles role update protection
func handleGuildRoleUpdate(s *discordgo.Session, m *discordgo.GuildRoleUpdate) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.RoleProtection {
		return
	}

	// Get audit logs to find who updated the role
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionRoleUpdate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionRoleUpdate && entry.TargetID == m.Role.ID {
				// Skip punishment if the user is an antinuke admin or owner
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) || isAntinukeOwner(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Role protection triggered")
				
				// Revert role changes (this would need to be implemented based on what changed)
				// For now, just apply punishment
				return
			}
		}
	}
}

// handleGuildRoleDelete handles role deletion protection
func handleGuildRoleDelete(s *discordgo.Session, m *discordgo.GuildRoleDelete) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.RoleProtection {
		return
	}

	// Get audit logs to find who deleted the role
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionRoleDelete), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionRoleDelete && entry.TargetID == m.RoleID {
				// Skip punishment if the user is an antinuke admin or owner
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) || isAntinukeOwner(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Role protection triggered")
				
				// Recreate the role (this would need the role data to be stored beforehand)
				// For now, just apply punishment
				return
			}
		}
	}
}

// handleGuildChannelCreate handles channel creation protection
func handleGuildChannelCreate(s *discordgo.Session, m *discordgo.ChannelCreate) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.ChannelProtection {
		return
	}

	// Get audit logs to find who created the channel
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionChannelCreate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionChannelCreate && entry.TargetID == m.Channel.ID {
				// Skip punishment if the user is an antinuke admin
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Channel protection triggered")
				
				// Delete the channel
				s.ChannelDelete(m.Channel.ID)
				return
			}
		}
	}
}

// handleGuildChannelUpdate handles channel update protection
func handleGuildChannelUpdate(s *discordgo.Session, m *discordgo.ChannelUpdate) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.ChannelProtection {
		return
	}

	// Get audit logs to find who updated the channel
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionChannelUpdate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionChannelUpdate && entry.TargetID == m.Channel.ID {
				// Skip punishment if the user is an antinuke admin
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Channel protection triggered")
				
				// Revert channel changes (this would need to be implemented based on what changed)
				// For now, just apply punishment
				return
			}
		}
	}
}

// handleGuildChannelDelete handles channel deletion protection
func handleGuildChannelDelete(s *discordgo.Session, m *discordgo.ChannelDelete) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.ChannelProtection {
		return
	}

	// Get audit logs to find who deleted the channel
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionChannelDelete), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionChannelDelete && entry.TargetID == m.Channel.ID {
				// Skip punishment if the user is an antinuke admin
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Channel protection triggered")
				
				// Recreate the channel (this would need the channel data to be stored beforehand)
				// For now, just apply punishment
				return
			}
		}
	}
}

// handleWebhooksUpdate handles webhook protection
func handleWebhooksUpdate(s *discordgo.Session, m *discordgo.WebhooksUpdate) {
	settings, exists := antinukeSettings[m.GuildID]
	if !exists || !settings.Enabled || !settings.WebhookProtection {
		return
	}

	// Get audit logs to find who created the webhook
	auditLogs, err := s.GuildAuditLog(m.GuildID, "", "", int(discordgo.AuditLogActionWebhookCreate), 10)
	if err != nil {
		return
	}

	for _, entry := range auditLogs.AuditLogEntries {
		if timestamp, err := discordgo.SnowflakeTimestamp(entry.ID); err == nil && time.Since(timestamp) < 5*time.Second {
			if *entry.ActionType == discordgo.AuditLogActionWebhookCreate {
				// Skip punishment if the user is an antinuke admin
				if isAntinukeAdmin(s, m.GuildID, entry.UserID) {
					return
				}
				
				// Apply punishment
				applyAntinukePunishment(s, m.GuildID, entry.UserID, settings.KickPunishment, "Webhook protection triggered")
				
				// Delete the webhook (this would need the webhook ID)
				// For now, just apply punishment
				return
			}
		}
	}
}

// handleGuildMemberAddRestore handles member addition for user restoration
func handleGuildMemberAddRestore(s *discordgo.Session, m *discordgo.GuildMemberAdd) {
	// Skip bots
	if m.User.Bot {
		return
	}
	
	log.Printf("Member joined: %s (ID: %s) in guild %s", m.User.Username, m.User.ID, m.GuildID)
	
	// Create a backup of the user's current state when they join
	backupKey := fmt.Sprintf("%s_%s", m.User.ID, m.GuildID)
	
	// Get current member data (they just joined, so they should have minimal roles)
	member, err := s.GuildMember(m.GuildID, m.User.ID)
	if err != nil {
		log.Printf("Error getting member data for %s: %v", m.User.Username, err)
		return
	}
	
	// Create backup of their current state
	userBackups[backupKey] = &UserBackup{
		UserID:    m.User.ID,
		GuildID:   m.GuildID,
		Roles:     member.Roles,
		Nickname:  member.Nick,
		Timestamp: time.Now(),
	}
	saveUserBackups()
	
	log.Printf("Created initial backup for %s in guild %s - Roles (%d): %v", m.User.Username, m.GuildID, len(member.Roles), member.Roles)
}

// handleVoiceStateUpdate handles voice state updates for vc role assignment
func handleVoiceStateUpdate(s *discordgo.Session, m *discordgo.VoiceStateUpdate) {
	log.Printf("DEBUG: Voice state update received - User: %s, Guild: %s, Channel: %s, Before: %s", 
		m.UserID, m.GuildID, m.ChannelID, func() string {
			if m.BeforeUpdate != nil {
				return m.BeforeUpdate.ChannelID
			}
			return "nil"
		}())
	
	// Skip if user is a bot
	if m.Member != nil && m.Member.User.Bot {
		log.Printf("DEBUG: Skipping bot user %s", m.UserID)
		return
	}
	
	// Get or create the vc role
	vcRoleID, err := getOrCreateVCRole(s, m.GuildID)
	if err != nil {
		log.Printf("Error getting/creating vc role for guild %s: %v", m.GuildID, err)
		return
	}
	log.Printf("DEBUG: VC role ID for guild %s: %s", m.GuildID, vcRoleID)
	
	// Check if user joined a voice channel (was not in vc before, now is)
	// Either BeforeUpdate is nil (user wasn't in VC before) OR BeforeUpdate.ChannelID is empty
	wasInVC := m.BeforeUpdate != nil && m.BeforeUpdate.ChannelID != ""
	nowInVC := m.ChannelID != ""
	
	if !wasInVC && nowInVC {
		log.Printf("DEBUG: User %s joined voice channel %s", m.UserID, m.ChannelID)
		// User joined a voice channel - give them the vc role
		err := s.GuildMemberRoleAdd(m.GuildID, m.UserID, vcRoleID)
		if err != nil {
			log.Printf("Error adding vc role to user %s: %v", m.UserID, err)
		} else {
			log.Printf("Added vc role to user %s in guild %s", m.UserID, m.GuildID)
		}
		
		// Start tracking VC hours
		key := fmt.Sprintf("%s_%s", m.UserID, m.GuildID)
		vcHours[key] = &VCHours{
			UserID:    m.UserID,
			GuildID:   m.GuildID,
			Hours:     0,
			LastUpdate: time.Now(),
		}
		saveVCHours()
		log.Printf("Started tracking VC hours for user %s in guild %s", m.UserID, m.GuildID)
		
		// Check if user joined a VC generator channel
		settings, exists := vcSettings[m.GuildID]
		if exists && settings.Enabled {
			var isPublicGenerator bool
			var isLockedGenerator bool
			
			if m.ChannelID == settings.PublicChannelID {
				isPublicGenerator = true
			} else if m.ChannelID == settings.LockedChannelID {
				isLockedGenerator = true
			}
			
			if isPublicGenerator || isLockedGenerator {
				// Create a new voice channel for the user
				user, err := s.User(m.UserID)
				if err != nil {
					log.Printf("Error getting user info: %v", err)
					return
				}
				
				channelName := fmt.Sprintf("%s's Channel", user.Username)
				var categoryID string
				
				if isPublicGenerator {
					// Create or get Public VC's category
					if settings.PublicCategoryID == "" {
						publicCategory, err := s.GuildChannelCreate(m.GuildID, "Public VC's", discordgo.ChannelTypeGuildCategory)
						if err != nil {
							log.Printf("Error creating public category: %v", err)
							return
						}
						settings.PublicCategoryID = publicCategory.ID
						saveVCSettings()
					}
					categoryID = settings.PublicCategoryID
				} else {
					// Create or get Private VC's category
					if settings.LockedCategoryID == "" {
						lockedCategory, err := s.GuildChannelCreate(m.GuildID, "Private VC's", discordgo.ChannelTypeGuildCategory)
						if err != nil {
							log.Printf("Error creating locked category: %v", err)
							return
						}
						settings.LockedCategoryID = lockedCategory.ID
						saveVCSettings()
					}
					categoryID = settings.LockedCategoryID
				}
				
				// Create the voice channel
				newChannel, err := s.GuildChannelCreateComplex(m.GuildID, discordgo.GuildChannelCreateData{
					Name:     channelName,
					Type:     discordgo.ChannelTypeGuildVoice,
					ParentID: categoryID,
				})
				if err != nil {
					log.Printf("Error creating voice channel: %v", err)
					return
				}
				
				// Store the channel info
				vcChannels[newChannel.ID] = &VCChannel{
					ChannelID:    newChannel.ID,
					GuildID:      m.GuildID,
					OwnerID:      m.UserID,
					OriginalName: channelName,
					IsLocked:     isLockedGenerator, // Locked generator creates locked channels
					UserLimit:    0,
					BannedUsers:  []string{},
					CreatedAt:    time.Now().Unix(),
				}
				saveVCChannels()
				
				// Move the user to their new channel
				s.GuildMemberMove(m.GuildID, m.UserID, &newChannel.ID)
				
				log.Printf("Created voice channel '%s' for user %s", channelName, m.UserID)
			}
		}
	} else if wasInVC && !nowInVC {
		// User left voice channel - update their hours
		key := fmt.Sprintf("%s_%s", m.UserID, m.GuildID)
		if vcHour, exists := vcHours[key]; exists {
			// Calculate time spent in VC
			timeSpent := time.Since(vcHour.LastUpdate)
			vcHour.Hours += timeSpent.Hours()
			vcHour.LastUpdate = time.Now()
			
			log.Printf("User %s left VC after %.2f hours (total: %.2f hours)", m.UserID, timeSpent.Hours(), vcHour.Hours)
			
			// Check for role thresholds
			checkVCRoleThresholds(s, m.GuildID, m.UserID, vcHour.Hours)
			
			saveVCHours()
		}
		
		// Check if user left their own created voice channel
		if m.BeforeUpdate != nil {
			vcChannel, exists := vcChannels[m.BeforeUpdate.ChannelID]
			if exists && vcChannel.OwnerID == m.UserID {
				// Check if channel is empty
				channel, err := s.Channel(m.BeforeUpdate.ChannelID)
				if err == nil {
					// Get voice states for this guild
					guild, err := s.Guild(m.GuildID)
					hasUsers := false
					if err == nil {
						for _, vs := range guild.VoiceStates {
							if vs.ChannelID == m.BeforeUpdate.ChannelID && vs.UserID != m.UserID {
								hasUsers = true
								break
							}
						}
					}
					
					// If no users left, delete the channel
					if !hasUsers {
						s.ChannelDelete(m.BeforeUpdate.ChannelID)
						delete(vcChannels, m.BeforeUpdate.ChannelID)
						saveVCChannels()
						log.Printf("Deleted empty voice channel '%s' owned by %s", channel.Name, m.UserID)
						
						// Check if we should delete the category (if it's empty)
						checkAndDeleteEmptyCategory(s, m.GuildID, vcChannel)
					}
				}
			}
		}
	} else if wasInVC && nowInVC {
		// User moved between voice channels - update their hours
		key := fmt.Sprintf("%s_%s", m.UserID, m.GuildID)
		if vcHour, exists := vcHours[key]; exists {
			// Calculate time spent in previous VC
			timeSpent := time.Since(vcHour.LastUpdate)
			vcHour.Hours += timeSpent.Hours()
			vcHour.LastUpdate = time.Now()
			
			log.Printf("User %s moved between VCs after %.2f hours (total: %.2f hours)", m.UserID, timeSpent.Hours(), vcHour.Hours)
			
			// Check for role thresholds
			checkVCRoleThresholds(s, m.GuildID, m.UserID, vcHour.Hours)
			
			saveVCHours()
		}
	} else {
		log.Printf("DEBUG: Voice state update conditions not met - wasInVC: %v, nowInVC: %v, Before: %s, Now: %s", 
			wasInVC, nowInVC,
			func() string {
				if m.BeforeUpdate != nil {
					return m.BeforeUpdate.ChannelID
				}
				return "nil"
			}(), m.ChannelID)
	}
	// Note: Users keep the vc role even after leaving voice channels
}

// updateUserBackup updates the backup for a user with their current roles
func updateUserBackup(s *discordgo.Session, guildID, userID string) {
	// Get current member data
	member, err := s.GuildMember(guildID, userID)
	if err != nil {
		log.Printf("Error getting member data for backup update: %v", err)
		return
	}
	
	// Create or update backup
	backupKey := fmt.Sprintf("%s_%s", userID, guildID)
	userBackups[backupKey] = &UserBackup{
		UserID:    userID,
		GuildID:   guildID,
		Roles:     member.Roles,
		Nickname:  member.Nick,
		Timestamp: time.Now(),
	}
	saveUserBackups()
	
	log.Printf("Updated backup for user %s in guild %s - Roles (%d): %v", member.User.Username, guildID, len(member.Roles), member.Roles)
}

// checkVCRoleThresholds checks if user qualifies for any VC role thresholds
func checkVCRoleThresholds(s *discordgo.Session, guildID, userID string, totalHours float64) {
	thresholds, exists := vcRoleThresholds[guildID]
	if !exists {
		return
	}
	
	// Get user's current roles
	member, err := s.GuildMember(guildID, userID)
	if err != nil {
		log.Printf("Error getting member for VC role check: %v", err)
		return
	}
	
	// Check each threshold
	for _, threshold := range thresholds {
		// Check if user has enough hours for this role
		if totalHours >= threshold.Hours {
			// Check if user already has this role
			hasRole := false
			for _, roleID := range member.Roles {
				if roleID == threshold.RoleID {
					hasRole = true
					break
				}
			}
			
			// Give the role if they don't have it
			if !hasRole {
				err := s.GuildMemberRoleAdd(guildID, userID, threshold.RoleID)
				if err != nil {
					log.Printf("Error giving VC role %s to user %s: %v", threshold.RoleID, userID, err)
				} else {
					log.Printf("Gave VC role %s to user %s for %.2f hours", threshold.RoleID, userID, totalHours)
				}
			}
		}
	}
}

// checkAndDeleteEmptyCategory checks if a category is empty and deletes it if so
func checkAndDeleteEmptyCategory(s *discordgo.Session, guildID string, vcChannel *VCChannel) {
	// Get VC settings for this guild
	settings, exists := vcSettings[guildID]
	if !exists {
		return
	}
	
	// Determine which category to check
	var categoryID string
	if vcChannel.IsLocked {
		categoryID = settings.LockedCategoryID
	} else {
		categoryID = settings.PublicCategoryID
	}
	
	// Get all channels in the guild
	guild, err := s.Guild(guildID)
	if err != nil {
		log.Printf("Error getting guild for category cleanup: %v", err)
		return
	}
	
	// Check if any channels in this category still exist
	hasChannels := false
	for _, channel := range guild.Channels {
		if channel.ParentID == categoryID && channel.Type == discordgo.ChannelTypeGuildVoice {
			// Check if this channel is not one of the generator channels
			if channel.ID != settings.PublicChannelID && channel.ID != settings.LockedChannelID {
				hasChannels = true
				break
			}
		}
	}
	
	// If no channels left in category, delete it
	if !hasChannels {
		s.ChannelDelete(categoryID)
		log.Printf("Deleted empty category %s", categoryID)
	}
}

// applyAntinukePunishment applies the configured punishment
func applyAntinukePunishment(s *discordgo.Session, guildID, userID, punishment, reason string) {
	switch punishment {
	case "kick":
		s.GuildMemberDeleteWithReason(guildID, userID, reason)
	case "ban":
		s.GuildBanCreateWithReason(guildID, userID, reason, 0)
	case "strip":
		// Remove all roles except @everyone with CPU-optimized parallel processing
		member, err := s.GuildMember(guildID, userID)
		if err == nil && len(member.Roles) > 0 {
			// Filter out @everyone role
			var rolesToRemove []string
			for _, roleID := range member.Roles {
				if roleID != guildID { // Don't remove @everyone role
					rolesToRemove = append(rolesToRemove, roleID)
				}
			}
			
			if len(rolesToRemove) > 0 {
				numWorkers := runtime.NumCPU() * 2 // 2 workers per CPU core
				if numWorkers > len(rolesToRemove) {
					numWorkers = len(rolesToRemove)
				}
				
				roleChan := make(chan string, len(rolesToRemove))
				var wg sync.WaitGroup
				
				// Start workers
				for i := 0; i < numWorkers; i++ {
					wg.Add(1)
					go func(workerID int) {
						defer wg.Done()
						for roleID := range roleChan {
							s.GuildMemberRoleRemove(guildID, userID, roleID)
						}
					}(i)
				}
				
				// Send roles to workers
				for _, roleID := range rolesToRemove {
					roleChan <- roleID
				}
				close(roleChan)
				wg.Wait()
			}
		}
	}
}