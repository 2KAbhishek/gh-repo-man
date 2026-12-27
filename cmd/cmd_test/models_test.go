package cmd_test

import (
	"reflect"
	"testing"

	"github.com/2KAbhishek/gh-repo-man/cmd"
)

func TestTopicNames(t *testing.T) {
	repo := cmd.Repo{
		Topics: []cmd.Topic{
			{Name: "go"},
			{Name: "cli"},
			{Name: "github"},
		},
	}

	expected := []string{"go", "cli", "github"}
	result := repo.TopicNames()

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("TopicNames() = %v, want %v", result, expected)
	}
}

func TestTopicNamesEmpty(t *testing.T) {
	repo := cmd.Repo{
		Topics: []cmd.Topic{},
	}

	expected := []string{}
	result := repo.TopicNames()

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("TopicNames() with empty topics = %v, want %v", result, expected)
	}
}

func TestRepoFullName(t *testing.T) {
	t.Run("with owner", func(t *testing.T) {
		repo := cmd.Repo{Name: "repo1", Owner: cmd.Owner{Login: "org"}}
		if got := repo.FullName(); got != "org/repo1" {
			t.Errorf("FullName() = %q, want %q", got, "org/repo1")
		}
	})

	t.Run("without owner", func(t *testing.T) {
		repo := cmd.Repo{Name: "repo1"}
		if got := repo.FullName(); got != "repo1" {
			t.Errorf("FullName() = %q, want %q", got, "repo1")
		}
	})
}
