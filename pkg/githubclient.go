// Copyright (c) 2026 Benjamin Borbe All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pkg

import (
	"context"
	stderrors "errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bborbe/errors"
	libhttp "github.com/bborbe/http"
	"github.com/golang/glog"
	gogithub "github.com/google/go-github/v62/github"
)

// githubAPIInflightBound caps the concurrent GitHub API requests this watcher
// issues. GitHub's secondary rate limit is a concurrency heuristic, so a retry
// that fires more requests in parallel makes it worse; four keeps the poll
// fan-out under the heuristic while leaving room to make progress.
const githubAPIInflightBound = 4

// ErrRateLimited is returned when the GitHub API responds with a rate-limit or
// abuse-rate-limit error.
var ErrRateLimited = stderrors.New("github rate limited")

// WorkflowRun holds the fields the watcher needs from a GitHub Actions workflow run.
type WorkflowRun struct {
	WorkflowID   int64
	RunID        int64 // run instance ID — used by jobs API (GET /actions/runs/{id}/jobs)
	Name         string
	HeadSHA      string
	Conclusion   string
	HTMLURL      string
	CreatedAt    time.Time
	DisplayTitle string    // display_title: commit message shown in GitHub UI
	HeadBranch   string    // head_branch: branch that triggered the run
	Event        string    // event: push / pull_request / schedule / workflow_dispatch / etc.
	StartedAt    time.Time // run_started_at: when execution began (not queuing time)
	UpdatedAt    time.Time // updated_at: last status change — completion time for done runs
}

// WorkflowJobInfo holds the failed job and step names for one failing workflow run.
// If no failed job is found in the response, JobName and FailedStepName are empty strings.
type WorkflowJobInfo struct {
	JobID          int64
	JobName        string
	FailedStepName string // first failed step's name; empty when not determinable
}

//counterfeiter:generate -o ../mocks/github_client.go --fake-name GitHubClient . GitHubClient

// GitHubClient abstracts the GitHub Actions API calls.
type GitHubClient interface {
	// GetWorkflowRuns returns completed workflow runs for a repo branch.
	// In-progress runs (empty Conclusion) are filtered out.
	GetWorkflowRuns(ctx context.Context, owner, repo, branch string) ([]WorkflowRun, error)

	// GetDefaultBranch returns the default branch name for a repository.
	GetDefaultBranch(ctx context.Context, owner, repo string) (string, error)

	// GetDefaultBranchHeadSHA returns the 40-char hex SHA of the branch tip.
	// Used as recovery_sha on a red→green transition (default-branch HEAD at close time).
	GetDefaultBranchHeadSHA(ctx context.Context, owner, repo, branch string) (string, error)

	// GetFileContent fetches the raw content of a file at the given ref.
	// Returns (nil, nil) if the file does not exist (HTTP 404 — the common case).
	// Returns (nil, ErrRateLimited) when rate-limited.
	// Returns (nil, err) for any other API error.
	GetFileContent(ctx context.Context, owner, repo, path, ref string) ([]byte, error)

	// GetJobsForRun returns info about failed jobs in a run.
	// Returns an empty slice (not an error) when the run has no failed jobs.
	// Returns (nil, ErrRateLimited) when rate-limited.
	// Returns (nil, err) for other API errors.
	GetJobsForRun(ctx context.Context, owner, repo string, runID int64) ([]WorkflowJobInfo, error)

	// GetJobLog fetches the plain-text log for a workflow job by following GitHub's
	// redirect to an Azure storage URL. Returns (nil, nil) when the URL is unavailable.
	// Returns (nil, err) for a non-nil error where the log should be omitted.
	// Rejects payloads > 1 MiB before truncation (returns (nil, err)).
	GetJobLog(ctx context.Context, owner, repo string, jobID int64) ([]byte, error)

	// ListOwnerRepos returns the names of every non-archived, non-fork
	// repository owned by `owner`. Owner kind (User vs Organization) is
	// detected via GET /users/<owner>; the method then calls ListByUser
	// or ListByOrg respectively, paginating with PerPage=100 until done.
	// Returns (nil, ErrRateLimited) when rate-limited.
	// Returns (nil, err) for any other API error (network, 401/403, 404).
	// Returns ([]string{}, nil) when the owner has zero eligible repos.
	ListOwnerRepos(ctx context.Context, owner string) ([]string, error)

	// RateLimitRemaining returns the requests remaining in the current primary
	// rate-limit window, as reported by the last core-bucket API response's
	// X-RateLimit-Remaining header, and whether such a response has been
	// observed at all. The bool is false until the first core-bucket header
	// arrives; a caller must not publish the zero value as a reading, because
	// "not measured yet" is not "quota exhausted".
	//
	// The build watcher runs its own GitHub App (APP_ID 4748047 dev / 4748049
	// prod), not the shared App used by the pr/release watchers, so this
	// reading covers only this watcher's bucket.
	RateLimitRemaining() (remaining int, measured bool)
}

// NewGitHubClient returns a GitHubClient backed by the real GitHub API.
// The httpClient must already carry authentication (App auth). The client's
// transport is wrapped to observe the core-bucket X-RateLimit-Remaining on
// every response, so RateLimitRemaining() reflects the shared App token's
// live quota. Every round trip is also counted by recorder (per-caller
// github_api_calls_total / github_api_rate_limited_total).
func NewGitHubClient(
	httpClient *http.Client,
	recorder GitHubAPIRecorder,
	apiBaseURL string,
) GitHubClient {
	c := &githubClient{}
	inner := httpClient.Transport
	if inner == nil {
		inner = http.DefaultTransport
	}
	// Chain, outermost first: retry → capture → limit → network. The retry sits
	// outside the capture so every attempt is counted and logged; the limiter is
	// innermost so it bounds actual requests, and a retry re-acquires a slot
	// rather than holding one across the wait.
	httpClient.Transport = libhttp.NewRoundTripperRetryWithBackoff(
		&rateCapturingTransport{
			inner: libhttp.NewRoundTripperLimitConcurrency(
				inner,
				githubAPIInflightBound,
				nil,
			),
			set:      c.setRateRemaining,
			log:      logNon2xxV2,
			recorder: recorder,
		},
		libhttp.RetryBackoffOptions{},
	)
	c.client = gogithub.NewClient(httpClient)
	applyAPIBaseURL(c.client, apiBaseURL)
	return c
}

// applyAPIBaseURL points the go-github client at an override base URL. An empty
// value keeps https://api.github.com. The path gets a trailing slash because
// go-github resolves request paths against it as a directory.
func applyAPIBaseURL(client *gogithub.Client, apiBaseURL string) {
	if apiBaseURL == "" {
		return
	}
	u, err := url.Parse(apiBaseURL)
	if err != nil {
		glog.Warningf("invalid GITHUB_API_BASE_URL %q, keeping the default: %v", apiBaseURL, err)
		return
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	client.BaseURL = u
}

type githubClient struct {
	client        *gogithub.Client
	mu            sync.Mutex
	rateRemaining int
	rateMeasured  bool
}

func (c *githubClient) setRateRemaining(n int) {
	c.mu.Lock()
	c.rateRemaining = n
	c.rateMeasured = true
	c.mu.Unlock()
}

func (c *githubClient) RateLimitRemaining() (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rateRemaining, c.rateMeasured
}

// rateCapturingTransport wraps an http.RoundTripper and records the primary
// rate-limit remaining from each response's X-RateLimit-Remaining header.
// GitHub scopes that header to the bucket named by X-RateLimit-Resource:
// "core" is the shared 12,500/hour token budget, but Search API responses
// report their own 30/min "search" bucket. Only the "core" bucket is
// captured; responses without the header (non-GitHub or legacy) are captured
// defensively. Same transport as github-pr-watcher (the fix there: scoping to
// core so a search response can't overwrite the gauge with a low number).
//
// The same capture point logs one line per non-2xx response (status, rate-limit
// bucket, remaining, Retry-After, body snippet) via log — the only record of
// whether a 429/403 is primary-quota exhaustion or secondary rate limiting.
// go-github does not log at its HTTP boundary, so without this line that
// evidence is lost. A nil log disables it.
//
// It also counts every round trip via recorder, transport errors included.
// A nil recorder disables counting.
type rateCapturingTransport struct {
	inner    http.RoundTripper
	set      func(int)
	log      func(string)
	recorder GitHubAPIRecorder
}

func (t *rateCapturingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.inner.RoundTrip(req)
	if t.recorder != nil {
		t.recorder.Record(req, resp, err)
	}
	if err != nil || resp == nil {
		return resp, err
	}
	t.captureRemaining(resp)
	if t.log != nil {
		logNon2xxResponse(req, resp, t.log)
	}
	return resp, err
}

// captureRemaining records the response's remaining quota when it belongs to
// the core rate-limit bucket.
func (t *rateCapturingTransport) captureRemaining(resp *http.Response) {
	if resource := resp.Header.Get("X-RateLimit-Resource"); resource != "" && resource != "core" {
		return
	}
	v := resp.Header.Get("X-RateLimit-Remaining")
	if v == "" {
		return
	}
	n, parseErr := strconv.Atoi(v)
	if parseErr != nil {
		return
	}
	t.set(n)
}

func (c *githubClient) GetWorkflowRuns(
	ctx context.Context,
	owner, repo, branch string,
) ([]WorkflowRun, error) {
	opts := &gogithub.ListWorkflowRunsOptions{
		Branch: branch,
		Status: "completed",
		ListOptions: gogithub.ListOptions{
			PerPage: 20,
		},
	}
	result, _, err := c.client.Actions.ListRepositoryWorkflowRuns(ctx, owner, repo, opts)
	if err != nil {
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return nil, ErrRateLimited
		}
		return nil, errors.Wrapf(
			ctx,
			err,
			"list workflow runs %s/%s branch=%s",
			owner,
			repo,
			branch,
		)
	}

	runs := make([]WorkflowRun, 0, len(result.WorkflowRuns))
	for _, run := range result.WorkflowRuns {
		if run.GetConclusion() == "" {
			continue
		}
		var createdAt time.Time
		if run.CreatedAt != nil {
			createdAt = run.CreatedAt.Time
		}
		runs = append(runs, WorkflowRun{
			WorkflowID:   run.GetWorkflowID(),
			RunID:        run.GetID(),
			Name:         run.GetName(),
			HeadSHA:      run.GetHeadSHA(),
			Conclusion:   run.GetConclusion(),
			HTMLURL:      run.GetHTMLURL(),
			CreatedAt:    createdAt,
			DisplayTitle: run.GetDisplayTitle(),
			HeadBranch:   run.GetHeadBranch(),
			Event:        run.GetEvent(),
			StartedAt:    run.GetRunStartedAt().Time,
			UpdatedAt:    run.GetUpdatedAt().Time,
		})
	}
	return runs, nil
}

func (c *githubClient) GetDefaultBranch(
	ctx context.Context,
	owner, repo string,
) (string, error) {
	repository, _, err := c.client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return "", ErrRateLimited
		}
		return "", errors.Wrapf(ctx, err, "get repository %s/%s", owner, repo)
	}
	return repository.GetDefaultBranch(), nil
}

func (c *githubClient) GetDefaultBranchHeadSHA(
	ctx context.Context,
	owner, repo, branch string,
) (string, error) {
	branchInfo, _, err := c.client.Repositories.GetBranch(ctx, owner, repo, branch, 1)
	if err != nil {
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return "", ErrRateLimited
		}
		return "", errors.Wrapf(ctx, err, "get branch %s/%s@%s", owner, repo, branch)
	}
	if branchInfo.GetCommit() == nil {
		return "", errors.Wrapf(ctx, err, "branch %s/%s@%s has no commit", owner, repo, branch)
	}
	return branchInfo.GetCommit().GetSHA(), nil
}

func (c *githubClient) GetFileContent(
	ctx context.Context,
	owner, repo, path, ref string,
) ([]byte, error) {
	opts := &gogithub.RepositoryContentGetOptions{Ref: ref}
	fileContent, _, _, err := c.client.Repositories.GetContents(ctx, owner, repo, path, opts)
	if err != nil {
		var ghErr *gogithub.ErrorResponse
		if stderrors.As(err, &ghErr) && ghErr.Response.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return nil, ErrRateLimited
		}
		return nil, errors.Wrapf(ctx, err, "get file content %s/%s/%s@%s", owner, repo, path, ref)
	}
	if fileContent == nil {
		return nil, nil
	}
	if fileContent.GetSize() > 1024*1024 {
		return nil, errors.Errorf(
			ctx,
			"file %s/%s/%s too large: %d bytes (max 1 MiB)",
			owner,
			repo,
			path,
			fileContent.GetSize(),
		)
	}
	decoded, err := fileContent.GetContent()
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "decode content %s/%s/%s", owner, repo, path)
	}
	return []byte(decoded), nil
}

func (c *githubClient) GetJobsForRun(
	ctx context.Context,
	owner, repo string,
	runID int64,
) ([]WorkflowJobInfo, error) {
	opts := &gogithub.ListWorkflowJobsOptions{Filter: "latest"}
	result, _, err := c.client.Actions.ListWorkflowJobs(ctx, owner, repo, runID, opts)
	if err != nil {
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return nil, ErrRateLimited
		}
		return nil, errors.Wrapf(
			ctx,
			err,
			"list jobs for run %d owner=%s repo=%s",
			runID,
			owner,
			repo,
		)
	}
	var infos []WorkflowJobInfo
	for _, job := range result.Jobs {
		if job.GetConclusion() != "failure" {
			continue
		}
		var failedStep string
		for _, step := range job.Steps {
			if step.GetConclusion() == "failure" {
				failedStep = step.GetName()
				break
			}
		}
		infos = append(infos, WorkflowJobInfo{
			JobID:          job.GetID(),
			JobName:        job.GetName(),
			FailedStepName: failedStep,
		})
	}
	return infos, nil
}

func (c *githubClient) GetJobLog(
	ctx context.Context,
	owner, repo string,
	jobID int64,
) ([]byte, error) {
	logURL, _, err := c.client.Actions.GetWorkflowJobLogs(ctx, owner, repo, jobID, 0)
	if err != nil {
		var rl *gogithub.RateLimitError
		var arl *gogithub.AbuseRateLimitError
		if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
			return nil, ErrRateLimited
		}
		return nil, errors.Wrapf(
			ctx,
			err,
			"get job log URL owner=%s repo=%s job=%d",
			owner,
			repo,
			jobID,
		)
	}
	if logURL == nil {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, logURL.String(), nil)
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "create log request job=%d", jobID)
	}
	resp, err := http.DefaultClient.Do(
		req,
	) // #nosec G107 — URL comes from GitHub API, not user input
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "fetch log job=%d", jobID)
	}
	defer resp.Body.Close()

	const maxBytes = 1024 * 1024 // 1 MiB
	// Read one extra byte to detect >1 MiB without reading the entire payload:
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)+1))
	if err != nil {
		return nil, errors.Wrapf(ctx, err, "read log body job=%d", jobID)
	}
	if len(data) > maxBytes {
		return nil, errors.Errorf(
			ctx,
			"log payload exceeds 1 MiB for job=%d (got %d bytes) — treating as suspicious",
			jobID,
			len(data),
		)
	}
	return data, nil
}

func (c *githubClient) ListOwnerRepos(ctx context.Context, owner string) ([]string, error) {
	user, _, err := c.client.Users.Get(ctx, owner)
	if err != nil {
		return nil, c.wrapRateLimitErr(ctx, err, "get user %s", owner)
	}

	isOrg := user.GetType() == "Organization"
	return c.listOwnerReposPaginated(ctx, owner, isOrg)
}

func (c *githubClient) listOwnerReposPaginated(
	ctx context.Context,
	owner string,
	isOrg bool,
) ([]string, error) {
	names := make([]string, 0, 32)
	page := 1
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		repos, resp, err := c.fetchRepoPage(ctx, owner, isOrg, page)
		if err != nil {
			return nil, c.wrapRateLimitErr(ctx, err, "list repos for %s page=%d", owner, page)
		}
		names = append(names, filterRepoNames(repos)...)
		if resp == nil || resp.NextPage == 0 {
			break
		}
		page = resp.NextPage
	}
	return names, nil
}

func (c *githubClient) fetchRepoPage(
	ctx context.Context,
	owner string,
	isOrg bool,
	page int,
) ([]*gogithub.Repository, *gogithub.Response, error) {
	if isOrg {
		opts := &gogithub.RepositoryListByOrgOptions{
			ListOptions: gogithub.ListOptions{PerPage: 100, Page: page},
		}
		return c.client.Repositories.ListByOrg(ctx, owner, opts)
	}
	opts := &gogithub.RepositoryListByUserOptions{
		ListOptions: gogithub.ListOptions{PerPage: 100, Page: page},
	}
	return c.client.Repositories.ListByUser(ctx, owner, opts)
}

func (c *githubClient) wrapRateLimitErr(
	ctx context.Context,
	err error,
	msg string,
	args ...interface{},
) error {
	var rl *gogithub.RateLimitError
	var arl *gogithub.AbuseRateLimitError
	if stderrors.As(err, &rl) || stderrors.As(err, &arl) {
		return ErrRateLimited
	}
	return errors.Wrapf(ctx, err, msg, args...)
}

func filterRepoNames(repos []*gogithub.Repository) []string {
	var names []string
	for _, repo := range repos {
		if repo.GetArchived() || repo.GetFork() {
			continue
		}
		name := repo.GetName()
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return names
}
