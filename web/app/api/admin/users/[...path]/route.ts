import { forwardAdmin } from "../../admin-proxy";

const idPattern = /^[A-Za-z0-9_-]{1,64}$/;
const rolePattern = /^[A-Z_]{1,32}$/;

export async function GET(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.join("/") !== "lookup") return Response.json({ error: "not found" }, { status: 404 });
  const email = new URL(request.url).searchParams.get("email") ?? "";
  return forwardAdmin(request, `/v1/admin/users?email=${encodeURIComponent(email)}`);
}

export async function POST(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.length !== 2 || !idPattern.test(path[0]) || path[1] !== "roles") return Response.json({ error: "not found" }, { status: 404 });
  return forwardAdmin(request, `/v1/admin/users/${path[0]}/roles`);
}

export async function DELETE(request: Request, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  if (path.length !== 3 || !idPattern.test(path[0]) || path[1] !== "roles" || !rolePattern.test(path[2])) {
    return Response.json({ error: "not found" }, { status: 404 });
  }
  return forwardAdmin(request, `/v1/admin/users/${path[0]}/roles/${path[2]}`);
}
