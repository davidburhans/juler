package github

import (
	"testing"
)

func TestParsePRURL(t *testing.T) {
    tests := []struct {
        name    string
        url     string
        wantOwner string
        wantRepo string
        wantNum int
        wantErr bool
    }{
        {
            name:    "valid url",
            url:     "https://github.com/owner/repo/pull/123",
            wantOwner: "owner",
            wantRepo: "repo",
            wantNum: 123,
            wantErr: false,
        },
        {
            name:    "valid url with dashes",
            url:     "https://github.com/my-org/my-repo/pull/456",
            wantOwner: "my-org",
            wantRepo: "my-repo",
            wantNum: 456,
            wantErr: false,
        },
        {
            name:    "invalid prefix",
            url:     "http://github.com/owner/repo/pull/123",
            wantErr: true,
        },
        {
            name:    "missing pull",
            url:     "https://github.com/owner/repo/issues/123",
            wantErr: true,
        },
        {
            name:    "invalid number",
            url:     "https://github.com/owner/repo/pull/abc",
            wantErr: true,
        },
        {
            name:    "short url",
            url:     "https://github.com/owner/repo",
            wantErr: true,
        },
		{
            name:    "complex repo name",
            url:     "https://github.com/davidburhans/pqaas/pull/77",
            wantOwner: "davidburhans",
            wantRepo: "pqaas",
            wantNum: 77,
            wantErr: false,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            owner, repo, num, err := ParsePRURL(tt.url)
            if (err != nil) != tt.wantErr {
                t.Errorf("ParsePRURL() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if !tt.wantErr {
                if owner != tt.wantOwner {
                    t.Errorf("ParsePRURL() owner = %v, want %v", owner, tt.wantOwner)
                }
                if repo != tt.wantRepo {
                    t.Errorf("ParsePRURL() repo = %v, want %v", repo, tt.wantRepo)
                }
                if num != tt.wantNum {
                    t.Errorf("ParsePRURL() num = %v, want %v", num, tt.wantNum)
                }
            }
        })
    }
}
