import { missingRepositoryWarning, repositoryOf } from "@/lib/report-link";

export function register(): void {
  if (!repositoryOf(process.env.REPORT_URL)) {
    console.warn(`warning: ${missingRepositoryWarning}`);
  }
}
