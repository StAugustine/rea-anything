const issueTemplate = "report.yml";
const reportField = "report-url";

export function repositoryOf(configured: string | undefined): URL | undefined {
  if (!configured) return undefined;
  let repository: URL;
  try {
    repository = new URL(configured);
  } catch {
    return undefined;
  }
  if (repository.protocol !== "https:" || repository.username !== "" || repository.search !== "" || repository.hash !== "") return undefined;
  if (repository.pathname.replace(/\/+$/, "").split("/").length !== 3) return undefined;
  return repository;
}

export function reportIssueUrl(configured: string | undefined, siteUrl: string, jobId: string): string | undefined {
  const repository = repositoryOf(configured);
  if (!repository) return undefined;
  const issue = new URL(`${repository.pathname.replace(/\/+$/, "")}/issues/new`, repository);
  issue.searchParams.set("template", issueTemplate);
  issue.searchParams.set(reportField, new URL(`/jobs/${encodeURIComponent(jobId)}/report`, siteUrl).toString());
  return issue.toString();
}

export const missingRepositoryWarning =
  "REPORT_URL is not set to an https repository URL (for example https://github.com/owner/repo); public reports will not show a way to report them";
