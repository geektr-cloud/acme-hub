import { describe, expect, it } from "vitest";
import { findCmdsProvider, parseCmdsSnapshot } from "./passkey-provider";

const aaguid = "7409272d-1ff9-4e10-9fc9-ac0019c124fd";
const png = (value: string): string => `data:image/png;base64,${value}`;
const svg = "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=";

describe("C-MDS provider derivation", () => {
  it("prefers zh-CN, then authenticator icons over provider logos", () => {
    const snapshot = parseCmdsSnapshot({
      [aaguid]: {
        friendlyNames: { "en-US": "YubiKey Bio", "zh-CN": "YubiKey 生物识别" },
        icon: png("aWNvbg"),
        iconDark: png("ZGFyaw"),
        providerLogoLight: png("bGlnaHQ"),
        providerLogoDark: png("bG9nbw"),
      },
    });

    expect(findCmdsProvider(snapshot, aaguid.toUpperCase())).toEqual({
      name: "YubiKey 生物识别",
      icon: png("aWNvbg"),
      icon_dark: png("ZGFyaw"),
    });
  });

  it("falls back to en-US and accepts base64 SVG ahead of provider logos", () => {
    const snapshot = parseCmdsSnapshot({
      [aaguid]: {
        friendlyNames: { "en-US": "YubiKey 5 NFC" },
        icon: svg,
        iconDark: svg,
        providerLogoLight: png("bGlnaHQ"),
        providerLogoDark: png("ZGFyaw"),
      },
    });

    expect(findCmdsProvider(snapshot, aaguid)).toEqual({
      name: "YubiKey 5 NFC",
      icon: svg,
      icon_dark: svg,
    });
  });

  it("uses icon before providerLogoDark for dark mode and accepts SVG-only entries", () => {
    const snapshot = parseCmdsSnapshot({
      [aaguid]: {
        friendlyNames: { "en-US": "Security Key" },
        icon: png("aWNvbg"),
        providerLogoDark: png("ZGFyaw"),
      },
      "d7781e5d-e353-46aa-afe2-3ca49f13332a": {
        friendlyNames: { "en-US": "SVG Key" },
        icon: svg,
      },
    });

    expect(findCmdsProvider(snapshot, aaguid)).toEqual({
      name: "Security Key",
      icon: png("aWNvbg"),
      icon_dark: png("aWNvbg"),
    });
    expect(
      findCmdsProvider(snapshot, "d7781e5d-e353-46aa-afe2-3ca49f13332a"),
    ).toEqual({ name: "SVG Key", icon: svg, icon_dark: svg });
  });

  it("rejects non-base64 SVG, remote URLs, non-images and unknown image MIME types", () => {
    const rejected = [
      "data:image/svg+xml,%3Csvg%3E%3C%2Fsvg%3E",
      "https://cdn.example.test/key.svg",
      "http://cdn.example.test/key.png",
      "data:text/html;base64,PHNjcmlwdD48L3NjcmlwdD4=",
      "data:image/bmp;base64,AQID",
    ];

    for (const icon of rejected) {
      const snapshot = parseCmdsSnapshot({
        [aaguid]: {
          friendlyNames: { "en-US": "Unsafe icon" },
          icon,
        },
      });
      expect(findCmdsProvider(snapshot, aaguid)).toEqual({
        name: "Unsafe icon",
        icon: null,
        icon_dark: null,
      });
    }
  });

  it("returns null for all-zero, unknown and unusable entries", () => {
    const snapshot = parseCmdsSnapshot({
      [aaguid]: { friendlyNames: { "zh-CN": "钥匙" } },
      "d7781e5d-e353-46aa-afe2-3ca49f13332a": {
        friendlyNames: { "fr-FR": "Sans nom anglais" },
        icon: png("aWNvbg"),
      },
    });

    expect(
      findCmdsProvider(snapshot, "00000000-0000-0000-0000-000000000000"),
    ).toBeNull();
    expect(
      findCmdsProvider(snapshot, "11111111-1111-4111-8111-111111111111"),
    ).toBeNull();
    expect(
      findCmdsProvider(snapshot, "d7781e5d-e353-46aa-afe2-3ca49f13332a"),
    ).toBeNull();
    expect(() => parseCmdsSnapshot([])).toThrow("Invalid C-MDS response");
  });
});
