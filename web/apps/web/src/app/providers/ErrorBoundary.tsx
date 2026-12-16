import { Component, type ErrorInfo, type ReactNode } from "react";
import { reportError } from "@/api/errors";
import { RouteError } from "@/components/ui/RouteError";

interface Props {
  children: ReactNode;
}

interface State {
  error: unknown;
}

/**
 * Catches failures above the router (providers, the shell). Route-level
 * failures are caught by TanStack Router's errorComponent instead.
 */
export class AppErrorBoundary extends Component<Props, State> {
  override state: State = { error: null };

  static getDerivedStateFromError(error: unknown): State {
    return { error };
  }

  override componentDidCatch(error: unknown, info: ErrorInfo): void {
    reportError(error, "app.render");
    if (info.componentStack) reportError(info.componentStack, "app.componentStack");
  }

  private reset = (): void => {
    this.setState({ error: null });
  };

  override render(): ReactNode {
    if (this.state.error) {
      return <RouteError error={this.state.error} reset={this.reset} />;
    }
    return this.props.children;
  }
}
