package organization

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// CheckDeploymentAccount verifies the target against ambient AWS credentials and
// an optional account reported by the deployment tool. A non-empty requiredTags
// map enables Organizations checks using the client's tag-reader credentials.
func (c Client) CheckDeploymentAccount(ctx context.Context, accountID, reportedAccountID string, requiredTags map[string]string) error {
	log.Print("Checking target AWS account ID format")
	if len(accountID) != 12 || strings.Trim(accountID, "0123456789") != "" {
		return fmt.Errorf("target AWS account ID must have 12 digits")
	}
	log.Printf("Deployment target account: %s", accountID)

	if reportedAccountID == "" {
		log.Print("Deployment tool did not report its AWS account. Continuing with STS identity check")
	} else {
		log.Printf("Checking AWS account reported by the deployment tool: %s", reportedAccountID)
		if reportedAccountID != accountID {
			return fmt.Errorf("deployment tool reported AWS account %s, expected %s", reportedAccountID, accountID)
		}
	}

	log.Print("Checking active AWS credentials with STS GetCallerIdentity")
	callerAccount, err := CallerAccountID(ctx, c.Region)
	if err != nil {
		return err
	}
	if callerAccount != accountID {
		return fmt.Errorf("active AWS credentials belong to account %s, expected %s", callerAccount, accountID)
	}
	log.Printf("STS confirmed active AWS account: %s", accountID)

	if len(requiredTags) == 0 {
		return nil
	}
	if c.Profile != "" {
		log.Printf("Using AWS Organizations profile %q", c.Profile)
	} else if c.RoleARN != "" {
		log.Printf("Using AWS Organizations tag-reader role %q", c.RoleARN)
	} else {
		log.Print("Using active AWS credentials to read Organizations tags")
	}

	log.Printf("Reading Organizations tags for account %s", accountID)
	tags, err := c.AccountTags(ctx, accountID)
	if err != nil {
		return err
	}
	for key, expected := range requiredTags {
		actual, present := tags[key]
		if !present {
			return fmt.Errorf("account %s is missing required Organizations tag %q", accountID, key)
		}
		if actual != expected {
			return fmt.Errorf("account %s has Organizations tag %s=%q, expected %q", accountID, key, actual, expected)
		}
	}
	log.Printf("Required Organizations tags verified for account %s", accountID)
	return nil
}
