import type { EchoExtensionView } from "../model/extension";
import { GitHubExtension } from "./ExtensionGitHub";
import { LocationExtension } from "./ExtensionLocation";
import { MusicExtension } from "./ExtensionMusic";
import { TweetExtension } from "./ExtensionTweet";
import { VideoExtension } from "./ExtensionVideo";
import { WebsiteExtension } from "./ExtensionWebsite";

/** Renders the typed attachment card carried by an Echo. */
export function EchoExtension({ extension }: { extension: EchoExtensionView }) {
  switch (extension.type) {
    case "website":
      return <WebsiteExtension payload={extension.payload} />;
    case "github_project":
      return <GitHubExtension repoUrl={extension.payload.repoUrl} />;
    case "music":
      return <MusicExtension url={extension.payload.url} />;
    case "video":
      return <VideoExtension videoId={extension.payload.videoId} />;
    case "tweet":
      return (
        <TweetExtension
          url={extension.payload.url}
          username={extension.payload.username}
          statusId={extension.payload.statusId}
        />
      );
    case "location":
      return <LocationExtension payload={extension.payload} />;
  }
}
