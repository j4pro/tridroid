import { render, screen } from "@solidjs/testing-library";
import App from "../App";

test("arithmetic sanity", () => {
  expect(1 + 1).toBe(2);
});

test("App renders the product name", () => {
  render(() => <App />);
  expect(screen.getByText("TriDroid")).toBeInTheDocument();
});
