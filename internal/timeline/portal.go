package timeline

import "strings"

// Timeline exports can use a OneCyber wrapper instead of a table-specific
// ActionType. Keep the original subtype in Fields, including legacy spellings.
// Unknown subtypes stay visible without inferring a category from a substring.
func portalCategory(subtype string) string {
	switch key(subtype) {
	case "connectionfailed", "connectionsuccess", "connectionrequest", "ingressfiletrasfer", "ingressfiletransfer", "potentialingresstooltransfer", "httpdataexfiltration", "standardencodingc2", "remoteaccesssoftware", "ndrzeekssh":
		return "Network"
	case "asepbyregistrymodification", "registryvalueset", "registryvaluedeleted", "registrykeycreated", "registrykeydeleted":
		return "Registry"
	case "processcreated", "powershellcommand", "powershellscriptblock":
		return "Process"
	case "filecreated", "filemodified", "filedeleted", "filerenamed":
		return "File"
	case "logonsuccess", "logonfailed":
		return "Sign-in"
	default:
		return "Other"
	}
}

func portalObject(k string) bool {
	switch k {
	case "cyberactiontype", "process", "initiatingprocess", "typeddetails":
		return true
	}
	return false
}

func portalAction(obj map[string]any) string {
	f := normalizedTaskFields(obj)
	a := key(f.text("actiontype"))
	if a != "onecyber" {
		return a
	}
	if subtype := f.text("cyberactiontypetypename"); subtype != "" {
		return key(subtype)
	}
	if m, ok := decodeExtra(f["cyberactiontype"]).(map[string]any); ok {
		return key(normalizedTaskFields(m).text("typename"))
	}
	return ""
}

// Qualify leaves by their complete source path. An initiating image cannot
// become the launched image. Ignore unrelated objects with similar names.
func portalFieldKey(path, action string) string {
	path = strings.ToLower(path)
	category := portalCategory(action)
	switch path {
	case "cyberactiontype.typename":
		return "cyberactiontypetypename"
	case "initiatingprocess.imagefile.filename":
		return "initiatingprocessfilename"
	case "initiatingprocess.imagefile.folderpath":
		return "initiatingprocessfolderpath"
	case "initiatingprocess.imagefile.sha1", "initiatingprocess.imagefile.sha256", "initiatingprocess.imagefile.md5":
		return "initiatingprocess" + strings.TrimPrefix(path, "initiatingprocess.imagefile.")
	case "initiatingprocess.commandline":
		return "initiatingprocesscommandline"
	case "initiatingprocess.processid":
		return "initiatingprocessid"
	case "initiatingprocess.processuniqueid":
		return "initiatingprocessuniqueid"
	case "process.commandline", "process.processid", "process.processuniqueid", "process.imagefile.filename", "process.imagefile.folderpath", "process.imagefile.sha1", "process.imagefile.sha256", "process.imagefile.md5":
		if category == "Process" {
			switch path {
			case "process.commandline":
				return "processcommandline"
			case "process.processid":
				return "processid"
			case "process.processuniqueid":
				return "processuniqueid"
			default:
				return strings.TrimPrefix(path, "process.imagefile.")
			}
		}
	case "typeddetails.remoteip", "typeddetails.remoteurl", "typeddetails.remoteport", "typeddetails.localport", "typeddetails.localip", "typeddetails.protocol", "typeddetails.destinationip", "typeddetails.destinationipaddress", "typeddetails.domainname", "typeddetails.url":
		if category == "Network" {
			return strings.TrimPrefix(path, "typeddetails.")
		}
	case "typeddetails.registrykey", "typeddetails.registryvaluename", "typeddetails.registryvaluedata", "typeddetails.registryvaluetype", "typeddetails.previousregistryvaluedata":
		if category == "Registry" {
			return strings.TrimPrefix(path, "typeddetails.")
		}
	case "typeddetails.command", "typeddetails.powershellcommand", "typeddetails.powershellcommandline", "typeddetails.scriptblocktext", "typeddetails.scriptblockid", "typeddetails.messagenumber", "typeddetails.messagetotal":
		if action == "powershellcommand" || action == "powershellscriptblock" {
			return strings.TrimPrefix(path, "typeddetails.")
		}
	case "typeddetails.filename", "typeddetails.folderpath", "typeddetails.sha1", "typeddetails.sha256", "typeddetails.md5":
		if category == "File" {
			return strings.TrimPrefix(path, "typeddetails.")
		}
	}
	return ""
}
