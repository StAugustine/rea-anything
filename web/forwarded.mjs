import http from "node:http";

const header = "x-forwarded-for";

export function withPeer(forwarded, peer) {
  if (!peer) {
    return forwarded;
  }
  const prior = Array.isArray(forwarded) ? forwarded.join(", ") : forwarded;
  return prior ? `${prior}, ${peer}` : peer;
}

const emit = http.Server.prototype.emit;

http.Server.prototype.emit = function emitWithPeer(event, ...rest) {
  const request = rest[0];
  if (event === "request" && request?.headers) {
    const value = withPeer(request.headers[header], request.socket?.remoteAddress);
    if (value) {
      request.headers[header] = value;
    }
  }
  return emit.call(this, event, ...rest);
};
