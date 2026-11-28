package organization

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Client reads AWS Organizations account tags through AWS CLI v2.
// Profile takes precedence over RoleARN. If both are empty, it uses ambient credentials.
type Client struct {
	Region          string
	Profile         string
	RoleARN         string
	RoleSessionName string
}

// CallerAccountID reports the AWS account of the ambient credentials.
func CallerAccountID(ctx context.Context, region string) (string, error) {
	out, err := awsOutput(ctx, region, nil, "sts", "get-caller-identity", "--query", "Account", "--output", "text")
	if err != nil {
		return "", fmt.Errorf("identify AWS caller: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// AccountTags returns the Organizations tags of an AWS account.
func (c Client) AccountTags(ctx context.Context, accountID string) (map[string]string, error) {
	args := []string{"organizations", "list-tags-for-resource", "--resource-id", accountID, "--query", "Tags", "--output", "json"}
	var credentials []string
	if c.Profile != "" {
		args = append(args, "--profile", c.Profile)
	} else if c.RoleARN != "" {
		var err error
		credentials, err = c.assumeRole(ctx)
		if err != nil {
			return nil, err
		}
	}

	out, err := awsOutput(ctx, c.Region, credentials, args...)
	if err != nil {
		return nil, fmt.Errorf("read AWS Organizations tags for account %s: %w", accountID, err)
	}
	var tags []struct{ Key, Value string }
	if err := json.Unmarshal(out, &tags); err != nil {
		return nil, fmt.Errorf("decode AWS Organizations tags: %w", err)
	}
	result := make(map[string]string, len(tags))
	for _, tag := range tags {
		if _, exists := result[tag.Key]; exists {
			return nil, fmt.Errorf("duplicate AWS Organizations tag key %q", tag.Key)
		}
		result[tag.Key] = tag.Value
	}
	return result, nil
}

func (c Client) assumeRole(ctx context.Context) ([]string, error) {
	sessionName := c.RoleSessionName
	if sessionName == "" {
		sessionName = "organizations-tag-reader"
	}
	out, err := awsOutput(ctx, c.Region, nil, "sts", "assume-role", "--role-arn", c.RoleARN,
		"--role-session-name", sessionName,
		"--query", "Credentials.[AccessKeyId,SecretAccessKey,SessionToken]", "--output", "text")
	if err != nil {
		return nil, fmt.Errorf("assume AWS Organizations reader role: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 3 {
		return nil, fmt.Errorf("STS returned incomplete role credentials")
	}
	return []string{
		"AWS_ACCESS_KEY_ID=" + fields[0],
		"AWS_SECRET_ACCESS_KEY=" + fields[1],
		"AWS_SESSION_TOKEN=" + fields[2],
		"AWS_SECURITY_TOKEN=" + fields[2],
	}, nil
}

func awsOutput(ctx context.Context, region string, extraEnv []string, args ...string) ([]byte, error) {
	args = append(args, "--no-cli-pager", "--no-cli-auto-prompt")
	if region != "" {
		args = append(args, "--region", region)
	}
	cmd := exec.CommandContext(ctx, "aws", args...)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	out, err := cmd.Output()
	if exitErr, ok := err.(*exec.ExitError); ok && len(exitErr.Stderr) > 0 {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
	}
	return out, err
}
