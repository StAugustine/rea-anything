import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { serialize, synthesize } from "../../fixtures/synthesize";
import { categories } from "./types";

const directory = fileURLToPath(new URL("../../fixtures/jobs/", import.meta.url));
const names = readdirSync(directory).filter((name) => name.endsWith(".json"));
const statuses = ["queued", "running", "completed", "failed", "budget_exceeded", "step_limit", "token_limit", "timeout"];
const confidences = ["observed", "inferred", "speculative"];

function load(name: string): Record<string, unknown> {
  return JSON.parse(readFileSync(directory + name, "utf8")) as Record<string, unknown>;
}

function findingsOf(job: Record<string, unknown>): Record<string, unknown>[] {
  return job["findings"] as Record<string, unknown>[];
}

describe("job fixtures", () => {
  it("cover the real kinds and outcomes exported so far", () => {
    expect(names).toEqual(
      expect.arrayContaining([
        "apk-level.json",
        "apk-level-m4.json",
        "asar-planted.json",
        "deb-hyperfine.json",
        "dotnet-paket.json",
        "elf-jq.json",
        "ipa-ish.json",
        "jar-commons-lang3.json",
        "macho-jq.json",
        "pe-jq.json",
      ]),
    );
  });

  it.each(names)("%s has the shape of a job detail response", (name) => {
    const job = load(name);
    expect(job["id"]).toMatch(/^[0-9a-f]{32}$/);
    expect(statuses).toContain(job["status"]);
    expect(job["mine"]).toBe(!name.startsWith("synth-public"));
    expect(["full", "sources"]).toContain(job["public_evidence"]);
    expect(typeof job["taken_down"]).toBe("boolean");
    expect(typeof job["redactions"]).toBe("number");
    const upload = job["upload"] as Record<string, unknown>;
    expect(upload["sha256"]).toMatch(/^[0-9a-f]{64}$/);
    expect(typeof upload["kind"]).toBe("string");
    expect(typeof upload["size"]).toBe("number");
    expect(Array.isArray(job["findings"])).toBe(true);
    if (job["status"] === "completed") {
      const overview = job["overview"] as Record<string, unknown>;
      expect(typeof overview["app_name"]).toBe("string");
      expect(typeof overview["headline"]).toBe("string");
    }
  });

  it.each(names)("%s holds only valid findings in order", (name) => {
    const findings = findingsOf(load(name));
    findings.forEach((finding, index) => {
      expect(finding["seq"]).toBe(index + 1);
      expect(categories).toContain(finding["category"]);
      expect(confidences).toContain(finding["confidence"]);
      expect(typeof finding["label"]).toBe("string");
      const evidence = finding["evidence"] as Record<string, unknown>[];
      expect(evidence.length).toBeGreaterThan(0);
      evidence.forEach((item) => expect(typeof item["source"]).toBe("string"));
    });
  });

  it.each(names)("%s carries no owner identity or model key", (name) => {
    const text = readFileSync(directory + name, "utf8");
    expect(text).not.toMatch(/"owner(_token)?"\s*:/);
    expect(text).not.toMatch(/sk-[A-Za-z0-9_-]{16,}/);
  });
});

describe("synthetic fixtures", () => {
  const generated = synthesize((name) => load(name + ".json"));

  it("are exactly what the generator writes from the real ones", () => {
    const committed = names.filter((name) => name.startsWith("synth-")).sort();
    expect(committed).toEqual(Object.keys(generated).map((name) => name + ".json").sort());
    for (const [name, job] of Object.entries(generated)) {
      expect(readFileSync(directory + name + ".json", "utf8")).toBe(serialize(job));
    }
  });

  it("stress the layout with 5, 20, 40 and 60 distinct findings", () => {
    for (const count of [5, 20, 40, 60]) {
      const labels = findingsOf(generated[`synth-findings-${count}`] ?? {}).map((finding) => finding["label"]);
      expect(labels).toHaveLength(count);
      expect(new Set(labels).size).toBe(count);
    }
  });

  it("cover every job status", () => {
    const seen = new Set(names.map((name) => load(name)["status"]));
    expect([...seen].sort()).toEqual([...statuses].sort());
  });

  it("show the public view without the owner's details", () => {
    const job = generated["synth-public"] ?? {};
    expect(job["visibility"]).toBe("public");
    expect(job["key_source"]).toBeUndefined();
    expect((job["upload"] as Record<string, unknown>)["filename"]).toBeUndefined();
  });

  it("show a report published without the evidence text, as the api would serve it to others", () => {
    const job = generated["synth-public-sources"] ?? {};
    expect(job["public_evidence"]).toBe("sources");
    expect(JSON.stringify(job)).not.toContain(`"detail"`);
    expect(findingsOf(job).length).toBeGreaterThan(0);
  });
});
