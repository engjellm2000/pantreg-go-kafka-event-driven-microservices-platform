import { forwardAdmin } from "../../admin-proxy";

const codePattern = /^[A-Z0-9_-]{1,40}$/;

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.join("/") !== "list") return Response.json({ error: "not found" }, { status: 404 });
  return forwardAdmin(request, "/v1/admin/coupons");
}

export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.join("/") === "create") return forwardAdmin(request, "/v1/admin/coupons");
  if (path.length === 2 && codePattern.test(path[0]) && path[1] === "deactivate") {
    return forwardAdmin(request, `/v1/admin/coupons/${path[0]}/deactivate`);
  }
  return Response.json({ error: "not found" }, { status: 404 });
}
