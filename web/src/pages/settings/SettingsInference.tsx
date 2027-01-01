import { useQueryClient } from "@tanstack/react-query";
import { Alert, Button, Label, TextInput, ToggleSwitch } from "flowbite-react";
import { useState, type SubmitEvent } from "react";
import {
  getGetInferenceQueryKey,
  getHealth,
  getListInferenceModelsQueryKey,
  useGetInference,
  useListInferenceModels,
  usePutInference,
} from "../../api/generated";
import { requestError } from "../../api/errors";
import { ModelField } from "./ModelField";

export function SettingsInference() {
  const queryClient = useQueryClient();
  const inference = useGetInference();
  const models = useListInferenceModels();
  const save = usePutInference();

  const [draft, setDraft] = useState<{
    chatBaseUrl: string;
    chatModel: string;
    vision: boolean;
    embeddingBaseUrl: string;
    embeddingModel: string;
    summaryBaseUrl: string;
    summaryModel: string;
  } | null>(null);
  const [chatAPIKey, setChatAPIKey] = useState("");
  const [embeddingAPIKey, setEmbeddingAPIKey] = useState("");
  const [summaryAPIKey, setSummaryAPIKey] = useState("");
  const [status, setStatus] = useState("");
  const [ok, setOk] = useState(false);
  const [checking, setChecking] = useState(false);

  const chatBaseUrl = draft?.chatBaseUrl ?? inference.data?.chat_base_url ?? "";
  const chatModel = draft?.chatModel ?? inference.data?.chat_model ?? "";
  const vision = draft?.vision ?? inference.data?.vision ?? false;
  const embeddingBaseUrl = draft?.embeddingBaseUrl ?? inference.data?.embedding_base_url ?? "";
  const embeddingModel = draft?.embeddingModel ?? inference.data?.embedding_model ?? "";
  const summaryBaseUrl = draft?.summaryBaseUrl ?? inference.data?.summary_base_url ?? "";
  const summaryModel = draft?.summaryModel ?? inference.data?.summary_model ?? "";

  function updateDraft(patch: Partial<NonNullable<typeof draft>>) {
    setDraft({
      chatBaseUrl,
      chatModel,
      vision,
      embeddingBaseUrl,
      embeddingModel,
      summaryBaseUrl,
      summaryModel,
      ...patch,
    });
  }

  async function onSave(event: SubmitEvent) {
    event.preventDefault();
    setStatus("Saving…");
    try {
      const body = {
        chat_base_url: chatBaseUrl,
        chat_model: chatModel,
        vision,
        embedding_base_url: embeddingBaseUrl,
        embedding_model: embeddingModel,
        summary_base_url: summaryBaseUrl,
        summary_model: summaryModel,
        ...(chatAPIKey.trim() ? { chat_api_key: chatAPIKey.trim() } : {}),
        ...(embeddingAPIKey.trim() ? { embedding_api_key: embeddingAPIKey.trim() } : {}),
        ...(summaryAPIKey.trim() ? { summary_api_key: summaryAPIKey.trim() } : {}),
      };
      const saved = await save.mutateAsync({ data: body });
      setChatAPIKey("");
      setEmbeddingAPIKey("");
      setSummaryAPIKey("");
      setDraft({
        chatBaseUrl: saved.chat_base_url,
        chatModel: saved.chat_model,
        vision: saved.vision,
        embeddingBaseUrl: saved.embedding_base_url,
        embeddingModel: saved.embedding_model,
        summaryBaseUrl: saved.summary_base_url,
        summaryModel: saved.summary_model,
      });
      await queryClient.invalidateQueries({ queryKey: getGetInferenceQueryKey() });
      await queryClient.invalidateQueries({ queryKey: getListInferenceModelsQueryKey() });
      setOk(true);
      setStatus(
        saved.vision === vision
          ? "Inference settings saved."
          : "Inference settings saved. Vision is off because the chat model cannot accept images.",
      );
    } catch (err) {
      setOk(false);
      setStatus(requestError(err, "Could not save inference settings."));
    }
  }

  async function onCheck() {
    setChecking(true);
    setStatus("Checking URLs…");
    try {
      const health = await getHealth();
      const chatOk = health.inference === "ok";
      const summaryOk = health.summary === "ok";
      const embedOk = health.embedding === "ok";
      setOk(chatOk && summaryOk && embedOk);
      setStatus(
        `Chat URL is ${chatOk ? "reachable" : "unreachable"}. Summary URL is ${summaryOk ? "reachable" : "unreachable"}. Embedding URL is ${embedOk ? "reachable" : "unreachable"}.`,
      );
    } catch (err) {
      setOk(false);
      setStatus(requestError(err, "Could not check inference URLs."));
    } finally {
      setChecking(false);
    }
  }

  return (
    <section>
      <p className="mb-4">
        Chat, summaries and embeddings are independent. Point each URL at an
        OpenAI-compatible server, or at <code>https://api.openai.com/v1</code>.
        Save a URL first to list its models. Each key is stored encrypted and is
        never shown again.
      </p>
      {inference.isError ? (
        <Alert className="mb-4" color="failure" role="status">
          {requestError(inference.error, "Could not load inference settings.")}
        </Alert>
      ) : null}
      <form className="grid gap-3.5" onSubmit={(event) => void onSave(event)}>
        <div className="grid gap-1.5">
          <Label htmlFor="chatBaseUrl">Chat base URL</Label>
          <TextInput
            id="chatBaseUrl"
            type="url"
            value={chatBaseUrl}
            onChange={(event) => updateDraft({ chatBaseUrl: event.target.value })}
            autoComplete="off"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="chatAPIKey">Chat API key</Label>
          <TextInput
            id="chatAPIKey"
            type="password"
            placeholder={inference.data?.chat_key_set ? "A key is stored" : "No key stored"}
            value={chatAPIKey}
            onChange={(event) => setChatAPIKey(event.target.value)}
            autoComplete="off"
          />
        </div>
        <ModelField
          id="chatModel"
          label="Chat model"
          value={chatModel}
          models={models.data?.chat ?? []}
          onChange={(value) => updateDraft({ chatModel: value })}
        />
        <ToggleSwitch
          checked={vision}
          label="Chat model accepts images"
          onChange={(checked) => updateDraft({ vision: checked })}
        />
        <div className="grid gap-1.5">
          <Label htmlFor="summaryBaseUrl">Summary base URL</Label>
          <TextInput
            id="summaryBaseUrl"
            type="url"
            value={summaryBaseUrl}
            onChange={(event) => updateDraft({ summaryBaseUrl: event.target.value })}
            autoComplete="off"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="summaryAPIKey">Summary API key</Label>
          <TextInput
            id="summaryAPIKey"
            type="password"
            placeholder={inference.data?.summary_key_set ? "A key is stored" : "No key stored"}
            value={summaryAPIKey}
            onChange={(event) => setSummaryAPIKey(event.target.value)}
            autoComplete="off"
          />
        </div>
        <ModelField
          id="summaryModel"
          label="Summary model"
          value={summaryModel}
          models={models.data?.summary ?? []}
          onChange={(value) => updateDraft({ summaryModel: value })}
        />
        <div className="grid gap-1.5">
          <Label htmlFor="embeddingBaseUrl">Embedding base URL</Label>
          <TextInput
            id="embeddingBaseUrl"
            type="url"
            value={embeddingBaseUrl}
            onChange={(event) => updateDraft({ embeddingBaseUrl: event.target.value })}
            autoComplete="off"
          />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="embeddingAPIKey">Embedding API key</Label>
          <TextInput
            id="embeddingAPIKey"
            type="password"
            placeholder={inference.data?.embedding_key_set ? "A key is stored" : "No key stored"}
            value={embeddingAPIKey}
            onChange={(event) => setEmbeddingAPIKey(event.target.value)}
            autoComplete="off"
          />
        </div>
        <ModelField
          id="embeddingModel"
          label="Embedding model"
          value={embeddingModel}
          models={models.data?.embedding ?? []}
          onChange={(value) => updateDraft({ embeddingModel: value })}
        />
        <div className="flex flex-wrap gap-2.5">
          <Button type="submit" disabled={save.isPending}>
            Save inference
          </Button>
          <Button color="light" type="button" onClick={() => void onCheck()} disabled={checking}>
            Check URLs
          </Button>
        </div>
      </form>
      {status ? (
        <Alert className="mt-4" color={ok ? "success" : "failure"} role="status">
          {status}
        </Alert>
      ) : null}
    </section>
  );
}
