import { Label, Select, TextInput } from "flowbite-react";
import { authLabel, parseToolAuth, type ToolAuth } from "../../lib/tools";
import { OAuthCallbackUrl } from "./OAuthCallbackUrl";

export function ToolAuthFields({
  idPrefix,
  auth,
  token,
  clientId,
  clientSecret,
  tokenHint,
  disabled,
  onAuth,
  onToken,
  onClientId,
  onClientSecret,
}: {
  idPrefix: string;
  auth: ToolAuth;
  token: string;
  clientId: string;
  clientSecret: string;
  tokenHint?: string;
  disabled?: boolean;
  onAuth: (auth: ToolAuth) => void;
  onToken: (token: string) => void;
  onClientId: (clientId: string) => void;
  onClientSecret: (clientSecret: string) => void;
}) {
  return (
    <>
      <div className="grid gap-1.5">
        <Label htmlFor={`${idPrefix}Auth`}>Auth method</Label>
        <Select
          id={`${idPrefix}Auth`}
          value={auth}
          disabled={disabled}
          onChange={(event) => onAuth(parseToolAuth(event.target.value))}
        >
          <option value="none">{authLabel("none")}</option>
          <option value="bearer">{authLabel("bearer")}</option>
          <option value="oauth">{authLabel("oauth")}</option>
        </Select>
      </div>
      {auth === "bearer" ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${idPrefix}Token`}>Bearer token</Label>
          {tokenHint ? <p className="m-0 text-[#5c5348]">{tokenHint}</p> : null}
          <TextInput
            id={`${idPrefix}Token`}
            type="password"
            value={token}
            disabled={disabled}
            onChange={(event) => onToken(event.target.value)}
            autoComplete="off"
          />
        </div>
      ) : null}
      {auth === "oauth" ? (
        <>
          <p className="m-0">
            Enter a client ID and secret when the authorization server needs a pre-registered
            client.
          </p>
          <OAuthCallbackUrl hint="Add this redirect URI to the OAuth client, then paste the client ID and secret below." />
          <div className="grid gap-1.5">
            <Label htmlFor={`${idPrefix}ClientId`}>OAuth client ID</Label>
            <TextInput
              id={`${idPrefix}ClientId`}
              value={clientId}
              disabled={disabled}
              onChange={(event) => onClientId(event.target.value)}
              autoComplete="off"
            />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${idPrefix}ClientSecret`}>OAuth client secret</Label>
            <TextInput
              id={`${idPrefix}ClientSecret`}
              type="password"
              value={clientSecret}
              disabled={disabled}
              onChange={(event) => onClientSecret(event.target.value)}
              autoComplete="off"
            />
          </div>
        </>
      ) : null}
    </>
  );
}
