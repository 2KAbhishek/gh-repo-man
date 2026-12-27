package cmd

import (
	"regexp"
	"time"
)

type Owner struct {
	Login string `json:"login"`
}

type Count struct {
	TotalCount int `json:"totalCount"`
}

type Topic struct {
	Name string `json:"name"`
}

type Language struct {
	Name string `json:"name"`
}

type Repo struct {
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	HTMLURL         string    `json:"url"`
	StargazerCount  int       `json:"stargazerCount"`
	ForkCount       int       `json:"forkCount"`
	Watchers        Count     `json:"watchers"`
	Issues          Count     `json:"issues"`
	Owner           Owner     `json:"owner"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	DiskUsage       int       `json:"diskUsage"`
	HomepageURL     string    `json:"homepageUrl"`
	IsFork          bool      `json:"isFork"`
	IsArchived      bool      `json:"isArchived"`
	IsPrivate       bool      `json:"isPrivate"`
	IsTemplate      bool      `json:"isTemplate"`
	Topics          []Topic   `json:"repositoryTopics"`
	PrimaryLanguage Language  `json:"primaryLanguage"`
}

const (
	JSONFields                    = "name,description,url,stargazerCount,forkCount,watchers,issues,owner,createdAt,updatedAt,diskUsage,homepageUrl,isFork,isArchived,isPrivate,isTemplate,repositoryTopics,primaryLanguage"
	DefaultRepoLimit              = "1000"
	DefaultAffiliations           = AffiliationOwner
	AffiliationOwner              = "owner"
	AffiliationCollaborator       = "collaborator"
	AffiliationOrganizationMember = "organization_member"
	AffiliationAll                = "all"
	GraphQLPageSize               = 100
	MaxUsernameLength             = 39
	MinUsernameLength             = 1
	MaxConcurrentClones           = 3
	CloneTimeoutMinutes           = 10
	DefaultContextTimeout         = 5 * time.Minute
)

var usernameRegex = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9\-_]*[a-zA-Z0-9])?$`)

// TopicNames extracts topic names as strings
func (r *Repo) TopicNames() []string {
	names := make([]string, len(r.Topics))
	for i, topic := range r.Topics {
		names[i] = topic.Name
	}
	return names
}

// FullName returns owner/name when owner login is set, otherwise name
func (r *Repo) FullName() string {
	if r.Owner.Login != "" {
		return r.Owner.Login + "/" + r.Name
	}
	return r.Name
}
