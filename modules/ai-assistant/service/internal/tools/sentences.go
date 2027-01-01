package tools

import (
	"strings"

	"it-platform/ai/internal/platform"
)

// codes are the facts the tools can state; the pages word each in every
// language, and sentences words them in English for the model.
var codes = []string{
	"log_line", "left_out", "unreadable", "not_allowed", "no_feature",
	"no_directory", "no_account", "more_accounts", "which_person", "account", "disabled", "not_disabled", "locked", "not_locked",
	"last_sign_in", "never_signed_in", "access_allowed", "access_refused", "access_not_by_group", "people_allowed", "people_refused",
	"not_installed", "not_installed_list", "server_unreachable", "feature", "feature_on_server",
	"health_ok", "health_problem", "all_ok", "disk_over_time", "memory_over_time", "no_log_lines", "module_line", "earlier_lines",
	"change", "change_refused", "no_changes", "only_newest_changes", "schedule", "destination", "backup_ok", "backup_failed",
	"backup_running", "never_ran", "platform_unknown", "platform_update", "platform_current", "module_update", "modules_current",
	"server_online", "server_offline", "server_waiting", "no_servers",
	"vpn_unavailable", "device_waiting", "vpn_access", "vpn_access_until", "vpn_no_access", "vpn_nobody",
	"note", "see_also", "no_note",
	"admin_sign_in_failed", "admin_sign_in_blocked", "change_failed", "only_newest_lines", "health_unchecked",
	"device_waiting_of", "vpn_access_key_expired",
	"wiki_page", "no_wiki_page", "file_found", "no_file_found", "search_partial", "event", "no_events", "event_all_day", "no_event_words",
	"my_task", "my_task_no_date", "no_tasks", "contact", "no_contact", "feature_ready", "feature_off", "feature_denied",
	"howto", "howto_off", "no_howto", "no_past_events",
	"file_match", "no_file_match", "file_search_part", "wiki_list", "no_wiki_pages", "folder_list", "folder_empty", "recent_list", "no_recent_list", "trash_list", "no_trash_list", "file_close", "contact_list", "no_contacts", "contact_close", "my_boards", "board_task", "board_task_no_date", "no_board_task", "you_are", "chat_message", "no_chat_message", "chat_unread", "no_unread", "no_mail_account", "no_mail", "mail", "mail_new", "mail_match", "mail_file_match", "no_mail_match", "mail_count", "mail_unread", "mail_waiting", "no_mail_news", "meeting", "no_meetings", "my_extension", "no_extension", "extensions",
	"document", "document_today", "document_part", "document_kind", "document_big", "document_scan", "document_damaged", "document_unread", "document_more", "no_documents",
}

var sentences = map[string]string{
	"document":         "The file {name}, changed {at}, says: {text}",
	"document_today":   "The file {name} was changed today, at {at}. It says: {text}",
	"document_part":    "The file {name}, changed {at}, is long and only its beginning was read: {text}",
	"document_kind":    "Not read, this kind of file can't be: {name}.",
	"document_big":     "Not read, too big: {name}.",
	"document_scan":    "Not read, it has no text (it may be a scan): {name}.",
	"document_damaged": "Not read, damaged or locked: {name}.",
	"document_unread":  "Not read, the model could not sum it up: {name}.",
	"document_more":    "{count} more files were not read.",
	"no_documents":     "No document matches.",

	"log_line":    "Log, {at}, {source}: {message}",
	"left_out":    "{count} more facts were left out.",
	"unreadable":  "Could not be read: {part}.",
	"not_allowed": "You are not allowed to read: {part}.",
	"no_feature":  "OfficeMarmot has no feature named {feature}, so it knows nothing about it. Installed: {names}.",

	"no_directory":        "No directory of accounts is installed or running.",
	"no_account":          "No account matches {name}.",
	"more_accounts":       "{count} accounts match; the first {shown} are shown.",
	"which_person":        "More than one account matches {name}: {names}.",
	"account":             "Account: {person} ({username}), groups: {groups}.",
	"disabled":            "The account of {person} is disabled.",
	"not_disabled":        "The account of {person} is not disabled.",
	"locked":              "The account of {person} is locked after too many wrong passwords.",
	"not_locked":          "The account of {person} is not locked.",
	"last_sign_in":        "{person} last signed in on {when}.",
	"never_signed_in":     "{person} has never signed in to the portal.",
	"access_allowed":      "{person} may use {module}.",
	"access_refused":      "{person} may not use {module}: none of their groups ({groups}) allows it.",
	"access_not_by_group": "Access to {module} is not controlled by groups, so this does not show who has it.",
	"people_allowed":      "People who may use {module} ({count}): {names}.",
	"people_refused":      "People who may not use {module} ({count}): {names}.",

	"not_installed":      "{module} is not installed.",
	"not_installed_list": "Not installed: {names}.",
	"server_unreachable": "{module} runs on the second server {server}, which does not answer.",
	"feature":            "{module} is {status}, version {version}.",
	"feature_on_server":  "{module} is {status}, version {version}, on the second server {server}.",

	"health_ok":        "{name}: {detail}.",
	"health_problem":   "{name} has a problem: {detail}.",
	"all_ok":           "Every health check that ran passed; features that are switched off are not checked.",
	"disk_over_time":   "Disk use was {first}% on {since} and is {last}% now; the highest was {highest}%.",
	"memory_over_time": "Memory use was {first}% on {since} and is {last}% now; the highest was {highest}%.",
	"no_log_lines":     "No matching log lines ({looked}).",
	"module_line":      "Log: {line}",
	"earlier_lines":    "{count} earlier lines were left out.",

	"change":              "{at}: {actor} did {what}.",
	"change_refused":      "{at}: {actor} tried {what} and was refused.",
	"no_changes":          "No matching changes in the audit log ({filter}).",
	"only_newest_changes": "Only the newest {count} of {total} audit entries were looked at.",
	"schedule":            "Automatic backups are set to: {schedule}.",
	"destination":         "Backups are kept: {destination}.",
	"backup_ok":           "A backup succeeded ({at}).",
	"backup_failed":       "A backup failed ({at}): {error}",
	"backup_running":      "A backup is running now (started {at}).",
	"never_ran":           "No backup has ever run.",
	"platform_unknown":    "Whether a newer OfficeMarmot exists is not known; this server has {current}.",
	"platform_update":     "OfficeMarmot {latest} is available; this server has {current}.",
	"platform_current":    "OfficeMarmot is up to date ({current}).",
	"module_update":       "{module} has a newer version, {latest}.",
	"modules_current":     "No newer module version is known, but the last update check may not have run.",
	"server_online":       "Server {server} is online, {free} GB of disk free. It runs: {names}.",
	"server_offline":      "Server {server} is {status}. It runs: {names}.",
	"server_waiting":      "Server {server} has not joined yet.",
	"no_servers":          "There is no second server.",
	"vpn_unavailable":     "The VPN or the directory is not installed or not running.",
	"device_waiting":      "Device {device} is waiting for approval (last seen {when}).",
	"vpn_access":          "{person} has VPN access.",
	"vpn_access_until":    "{person} has VPN access. Their setup key only adds a new device and expires {until}.",
	"vpn_no_access":       "{person} has no VPN access.",
	"vpn_nobody":          "Nobody has VPN access.",

	"note":     "OfficeMarmot notes, {title}: {text}",
	"see_also": "Other notes: {names}.",

	"admin_sign_in_failed":   "{at}: someone failed to sign in as an administrator.",
	"admin_sign_in_blocked":  "{at}: someone was blocked from signing in as an administrator after too many tries.",
	"change_failed":          "{at}: {actor} tried {what} and it failed; it may be partly done.",
	"only_newest_lines":      "Only the newest {count} of {total} matching log lines were looked at.",
	"health_unchecked":       "{name} could not be checked: {detail}.",
	"device_waiting_of":      "Device {device} of {person} is waiting for approval (last seen {when}).",
	"vpn_access_key_expired": "{person} has VPN access. Their setup key expired on {until}; devices already added keep working.",
	"no_note":                "OfficeMarmot has no note about {topic}.",

	"wiki_list":          "Your wiki pages ({count}): {names}.",
	"no_wiki_pages":      "There are no wiki pages you may read.",
	"folder_list":        "Folder {folder}: {names}.",
	"folder_empty":       "Folder {folder} is empty.",
	"file_match":         "The file {name} says: {text}",
	"mail_match":         "Email from {from} on {at}, {subject}, says: {text}",
	"mail_file_match":    "The file {name}, attached to the email from {from} on {at}, {subject}, says: {text}",
	"no_mail_match":      "No email of yours says that.",
	"mail_count":         "Exactly {unread} of the emails below are new and unread. The other {waiting} were already read: they are not new, they wait for your answer.",
	"mail_unread":        "NEW, unread: email from {from} on {at}, {subject}: {text}",
	"mail_waiting":       "NOT NEW, already read but not answered: email from {from} on {at}, {subject}: {text}",
	"no_mail_news":       "No new email, and none waiting for your answer.",
	"no_file_match":      "Looking inside your files, none of your files says that ({count} read).",
	"file_search_part":   "Only {read} of {total} files could be read.",
	"recent_list":        "Your newest files: {names}.",
	"no_recent_list":     "You have no recent files.",
	"trash_list":         "In your Trash: {names}.",
	"no_trash_list":      "Your Trash is empty.",
	"file_close":         "A close name, maybe the one meant: {path}",
	"contact_list":       "Contacts ({count}): {names}.",
	"no_contacts":        "Your address books are empty.",
	"contact_close":      "Close names, maybe meant: {names}.",
	"my_boards":          "Your task boards: {names}.",
	"board_task":         "Task {title} on {board}, column {column}, assigned to {who}, due {due}.",
	"board_task_no_date": "Task {title} on {board}, column {column}, assigned to {who}.",
	"no_board_task":      "No task on your boards is assigned to {name}.",
	"you_are":            "You are {name}, in these groups: {names}.",
	"chat_message":       "Chat from {from} on {at}: {text}",
	"no_chat_message":    "No chat message of yours mentions {words}.",
	"chat_unread":        "Unread chat messages, by conversation: {names}.",
	"no_unread":          "No unread chat messages.",
	"no_mail_account":    "Your email is not connected in OfficeMarmot.",
	"no_mail":            "No email was found.",
	"mail":               "Email from {from} on {at}, {subject}: {text}",
	"mail_new":           "Unread email from {from} on {at}, {subject}: {text}",
	"meeting":            "Meeting on {at}, speakers: {names}.",
	"no_meetings":        "No meeting transcript you may read.",
	"my_extension":       "Your phone extension is {number}.",
	"no_extension":       "You have no extension yet.",
	"extensions":         "Extensions: {names}.",
	"no_past_events":     "Nothing was in the calendar in the last {days} days.",
	"howto":              "How to, {title}: {text}",
	"howto_off":          "{title}: {module} is not available to you, so this cannot be done here.",
	"no_howto":           "OfficeMarmot has no how-to about {topic}.",
	"wiki_page":          "Wiki page {title}: {text}",
	"no_wiki_page":       "No wiki page you may read mentions {words}.",
	"file_found":         "File or folder: {path}",
	"no_file_found":      "No file or folder of yours has {name} in its name.",
	"search_partial":     "Not everything could be searched.",
	"event":              "{at}: {title}.",
	"event_all_day":      "{day} (all day): {title}.",
	"no_event_words":     "No event with {words} in the next {days} days.",
	"no_events":          "Nothing in the calendar for the next {days} days.",
	"my_task":            "Your task {title}, on {board} in {column}, is due {due}.",
	"my_task_no_date":    "Your task {title}, on {board} in {column}, has no date.",
	"no_tasks":           "No task is assigned to you.",
	"contact":            "{name}: {reach}",
	"no_contact":         "No contact matches {name}.",
	"feature_ready":      "{module} is working.",
	"feature_off":        "{module} is not available now.",
	"feature_denied":     "Your groups do not allow {module}.",
}

// English is a fact as the model reads it.
func English(f platform.Finding) string {
	s := sentences[f.Code]
	if s == "" {
		return f.Code
	}
	var pairs []string
	for k, v := range f.Params {
		if k == "destination" && places[v] != "" {
			v = places[v]
		}
		pairs = append(pairs, "{"+k+"}", v)
	}
	// One pass, so a value holding {…} stays as it is.
	return strings.NewReplacer(pairs...).Replace(s)
}
