package mcp

import (
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lin-snow/ech0/internal/auth/authz"
)

// tool is one entry in the curated catalog. Scopes are admission
// requirements, not labels: a grant that lacks them never sees the tool.
type tool struct {
	name        string
	description string
	scopes      []authz.Scope
	add         func(*sdkmcp.Server, *Server, *sdkmcp.Tool)
}

var (
	readEchoes    = []authz.Scope{authz.ScopeEchoRead}
	writeEchoes   = []authz.Scope{authz.ScopeEchoWrite}
	readFiles     = []authz.Scope{authz.ScopeFileRead}
	writeFiles    = []authz.Scope{authz.ScopeFileWrite}
	readHooks     = []authz.Scope{authz.ScopeWebhookRead}
	writeHooks    = []authz.Scope{authz.ScopeWebhookWrite}
	readUsers     = []authz.Scope{authz.ScopeUserRead}
	writeSelf     = []authz.Scope{authz.ScopeUserWrite}
	moderate      = []authz.Scope{authz.ScopeCommentModerate}
	writeComments = []authz.Scope{authz.ScopeCommentWrite}
)

// catalog is intentionally small. Every entry must be something a model can
// choose from a list without reading the API docs.
var catalog = []tool{
	{"echoes_search", "Search the timeline with filters and cursor pagination.", readEchoes, addEchoesSearch},
	{"echoes_get", "Read one Echo, including its attachments, tags, and reactions.", readEchoes, addEchoesGet},
	{"echoes_random", "Read one random post the caller may see.", readEchoes, addEchoesRandom},
	{"echoes_create", "Publish an Echo. Tag ids must already exist.", writeEchoes, addEchoesCreate},
	{"echoes_update", "Replace an Echo's editable state; pass version for optimistic concurrency.", writeEchoes, addEchoesUpdate},
	{"echoes_delete", "Delete an Echo and its attachment links. File rows survive.", writeEchoes, addEchoesDelete},
	{"echoes_react", "Add or remove one reaction on an Echo.", writeEchoes, addEchoesReact},
	{"echoes_like", "Like an Echo as the caller.", writeEchoes, addEchoesLike},
	{"echoes_unlike", "Remove the caller's like from an Echo.", writeEchoes, addEchoesUnlike},

	{"tags_list", "List tags with usage counts.", readEchoes, addTagsList},
	{"tags_create", "Create a tag, or return the existing tag with the same name.", writeEchoes, addTagsCreate},
	{"tags_delete", "Delete a tag and detach it from every post.", []authz.Scope{authz.ScopeTagManage}, addTagsDelete},

	{"comments_list", "Read the approved comment thread under one Echo.", readEchoes, addCommentsList},
	{"comments_form", "Get a short-lived submission token before creating a comment.", readEchoes, addCommentsForm},
	{"comments_create", "Post a comment as the token's account.", writeComments, addCommentsCreate},
	{"comments_admin_list", "List comments in any moderation state.", moderate, addCommentsAdminList},
	{"comments_review", "Approve, reject, pin, or unpin a comment.", moderate, addCommentsReview},
	{"comments_delete", "Delete a comment owned by the caller.", writeComments, addCommentsDelete},

	{"files_list", "List file metadata with filters and cursor pagination.", readFiles, addFilesList},
	{"files_get", "Read one file's metadata. Bytes are not part of MCP.", readFiles, addFilesGet},
	{"files_delete", "Delete a file and its bytes.", writeFiles, addFilesDelete},

	{"users_list", "List accounts. Administrators only.", readUsers, addUsersList},
	{"users_me", "Replace the caller's profile fields.", writeSelf, addUsersMe},

	{"webhooks_list", "List outbound webhook endpoints.", readHooks, addWebhooksList},
	{"webhooks_test", "Send one probe to a webhook without retry.", writeHooks, addWebhooksTest},

	{"instance_info", "Read the public site name, URL, locale, and registration policy.", nil, addInstanceInfo},
}

// toolScopes is the gate's pre-dispatch index. The SDK also hides tools from
// tools/list, but a direct tools/call needs the same decision at the HTTP
// layer so a client sees insufficient_scope instead of an unknown tool.
var toolScopes = func() map[string][]authz.Scope {
	out := make(map[string][]authz.Scope, len(catalog))
	for _, tool := range catalog {
		out[tool.name] = tool.scopes
	}
	return out
}()
