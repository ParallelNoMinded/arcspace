import type { ComponentProps } from "react";
import { Landing } from "../components/Landing";

export function LandingPage(props: ComponentProps<typeof Landing>) {
  return <Landing {...props} />;
}
