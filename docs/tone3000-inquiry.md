# Draft email to TONE3000 support (unsent)

**To** support@tone3000.com

**Subject** Can FretTTY use text attribution in a Linux terminal with TONE3000 Select?

Hello TONE3000 team,

I’m developing FretTTY, an independent open-source guitar amp for Linux. It runs in a terminal as small as 38 columns by 10 lines. Many terminals can’t display images. Before implementing an integration, I’d like to check whether the following design would meet your Design Requirements and API Terms.

Users would open TONE3000 from the block where they add or replace a tone. An introductory screen would say “Powered by TONE3000” and explain that users can choose a public tone on your site. Continuing would open Select in the system browser. Back in FretTTY, users would choose a specific model and confirm before downloading that one file.

Here’s a fictional example of a loaded block:

```text
RIG  2/4 L  ON   MUTED
[TONE3000] Dawn 12
Amp + Cab   NAM A2   Edge
@demo_player    CC BY 4.0
F3 Details    F2 Browse TONE3000
```

Could you advise on four points?

1. **Branding and images.** Would you accept the introductory wording above and the full TONE3000 name in plain text throughout the terminal, including on loaded blocks, in place of graphical logos, marks and tone images? If images are required, could we limit the integration to terminals that support them? What should we display if a tone has no image or if required images are unavailable offline?
2. **Browsing and details.** Can we rely on Select for catalog browsing, Favorites, Created, Downloaded, account identity, images and avatars while the terminal shows the selected tone’s details, creator, license, source link and model selector? Browse would remain available throughout. Could we use Load Tone when reopening a known tone ID?
3. **Offline use.** May we keep a user-requested model, attribution metadata and any required images locally for offline playback after restart? How should we detect revoked access and what must we delete on revocation or a deletion request?
4. **Independent distribution.** Would a GitHub README with your official full logo, a description of the benefit and a link to your site qualify as our product page? If the project has no dedicated marketing channels, how should we meet the other cross-promotion guidelines?

Thank you for helping me work out what would be appropriate for a terminal application.

Best regards,
FretTTY maintainer
