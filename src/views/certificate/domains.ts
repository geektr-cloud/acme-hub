/**
 * Merge a certificate's common name and SAN entries into one display list.
 *
 * Domains are normalized to lowercase and deduplicated with DNS
 * case-insensitive semantics. Ordering compares the domain with its labels
 * reversed, so entries that share a parent domain stay grouped and the
 * shared suffix is compared first:
 *
 *   `a.example.com` → `com.example.a`, `b.example.net` → `net.example.b`
 *
 * The comparison itself is an ordinary ascending `localeCompare` on those
 * transformed strings. Wildcards are preserved as ordinary entries; since
 * `*` (U+002A) sorts before letters, `*.example.com` lands after
 * `example.com` but before `a.example.com`.
 */
export function mergeCertificateDomains(
  commonName: string,
  sans: readonly string[],
): string[] {
  const unique = new Set<string>();
  for (const entry of [commonName, ...sans]) {
    const domain = entry.trim().toLowerCase();
    if (domain) unique.add(domain);
  }
  return [...unique].toSorted((a, b) =>
    a
      .split(".")
      .reverse()
      .join(".")
      .localeCompare(b.split(".").reverse().join(".")),
  );
}
