package main

import (
	"testing"
	"time"

	"proxvn/backend/internal/database"
)

func TestRelatedBlogPostsPrefersSharedTopicSameLanguage(t *testing.T) {
	now := time.Now()
	post := database.BlogPost{Language: "en", Slug: "host-minecraft-server-without-port-forwarding", Title: "Host a Minecraft server", Status: "published"}
	all := []database.BlogPost{
		post,
		{Language: "en", Slug: "test-webhooks-on-localhost", Title: "Test webhooks", Status: "published", UpdatedAt: now},
		{Language: "en", Slug: "host-minecraft-bedrock-server-no-port-forwarding", Title: "Minecraft Bedrock server", Status: "published", UpdatedAt: now.Add(-time.Hour)},
		{Language: "vi", Slug: "mo-server-minecraft", Title: "Minecraft server", Status: "published", UpdatedAt: now},
		{Language: "en", Slug: "minecraft-draft", Title: "Minecraft server draft", Status: "draft", UpdatedAt: now},
	}
	got := relatedBlogPosts(post, all, 4)
	if len(got) != 2 || got[0].Slug != "host-minecraft-bedrock-server-no-port-forwarding" || got[1].Slug != "test-webhooks-on-localhost" {
		t.Fatalf("unexpected related posts: %+v", got)
	}
}
