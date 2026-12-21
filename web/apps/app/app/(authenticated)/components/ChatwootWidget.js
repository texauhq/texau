"use client";

import { useEffect } from "react";
import { useUser } from "@repo/auth/client";

export default function ChatwootWidget() {
  const { user } = useUser();

  useEffect(() => {
    const websiteToken = process.env.NEXT_PUBLIC_CHATWOOT_WEBSITE_TOKEN || "";
    if (!websiteToken) return;

    // Client-only widget loader (uses window/document)
    window.chatwootSettings = {
      hideMessageBubble: false,
      position: "right", // left | right
      locale: "en",
      type: "standard", // standard | expanded_bubble
    };

    const BASE_URL = "https://app.chatwoot.com";
    const SCRIPT_ID = "chatwoot-sdk";

    const setChatwootUser = async () => {
      if (!user?.id) return;
      const email = user.emailAddresses?.at(0)?.emailAddress;
      const name = `${user.firstName || ""} ${user.lastName || ""}`.trim() || undefined;
      const avatar_url = user.imageUrl || undefined;
      const phone_number = user.phoneNumbers?.at(0)?.phoneNumber;

      let hash;
      try {
        const res = await fetch("/api/chatwoot/hash", { cache: "no-store" });
        if (res.ok) {
          const data = await res.json();
          hash = data.hash;
        }
      } catch {
        // HMAC not configured or network error — widget still works without identifier_hash
      }

      window.$chatwoot?.setUser?.(user.id, {
        ...(email ? { email } : {}),
        ...(name ? { name } : {}),
        ...(avatar_url ? { avatar_url } : {}),
        ...(phone_number ? { phone_number } : {}),
        ...(hash ? { identifier_hash: hash } : {}),
      });
    };

    const trySetChatwootUser = (attempt = 0) => {
      // Retry a few times until widget API is ready (covers fast route transitions)
      if (window.$chatwoot?.setUser) {
        setChatwootUser();
        return;
      }
      if (attempt >= 10) return;
      setTimeout(() => trySetChatwootUser(attempt + 1), 300);
    };

    // Avoid injecting the script multiple times during client navigations.
    if (document.getElementById(SCRIPT_ID)) {
      // If SDK already present, ensure it is running.
      if (window.chatwootSDK?.run) {
        window.chatwootSDK.run({
          websiteToken,
          baseUrl: BASE_URL,
        });
      }
      trySetChatwootUser();
      return;
    }

    const script = document.createElement("script");
    script.id = SCRIPT_ID;
    script.src = `${BASE_URL}/packs/js/sdk.js`;
    script.async = true;
    script.onload = () => {
      window.chatwootSDK?.run?.({
        websiteToken,
        baseUrl: BASE_URL,
      });
      trySetChatwootUser();
    };

    document.head.appendChild(script);
  }, [user]);

  return null;
}
