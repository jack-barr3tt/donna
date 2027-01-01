import { Link } from "@tanstack/react-router";
import { Alert, Button, Drawer, Sidebar, SidebarItem, SidebarItemGroup, SidebarItems } from "flowbite-react";
import { useListThreadsInfinite, type ThreadListItem } from "../../api/generated";
import { requestError } from "../../api/errors";
import { useAuth } from "../../components/useAuth";
import { captureDayKey, formatCaptureDay } from "../../lib/days";
import { threadListLabel } from "../../lib/threadList";
import { LoadMore } from "../../components/LoadMore";
import { DayRule } from "./DayRule";

type ChatDay = {
  day: string;
  label: string;
  threads: ThreadListItem[];
};

function groupByDay(threads: ThreadListItem[]): ChatDay[] {
  const groups: ChatDay[] = [];
  for (const thread of threads) {
    const day = captureDayKey(thread.captured_at, thread.captured_tz);
    const last = groups[groups.length - 1];
    if (!last || last.day !== day) {
      groups.push({
        day,
        label: formatCaptureDay(thread.captured_at, thread.captured_tz),
        threads: [thread],
      });
      continue;
    }
    last.threads.push(thread);
  }
  return groups;
}

export function ChatSidebar({
  threadId,
  open,
  onSelect,
  onClose,
  onNewChat,
}: {
  threadId?: string;
  open: boolean;
  onSelect: () => void;
  onClose: () => void;
  onNewChat: () => void;
}) {
  const { loggedIn } = useAuth();
  const threadsQuery = useListThreadsInfinite(undefined, {
    query: {
      enabled: loggedIn,
      refetchInterval: 5000,
      refetchOnWindowFocus: true,
      initialPageParam: undefined,
      getNextPageParam: (lastPage) => lastPage.cursor,
    },
  });
  const threads = threadsQuery.data?.pages.flatMap((page) => page.threads) ?? [];
  const days = groupByDay(threads);

  return (
    <Drawer open={open} onClose={onClose} position="left" inert={!open}>
      <Sidebar aria-label="Chats">
        <div className="shrink-0 border-b border-[#d7d0c4] bg-[#efeae1] pb-3">
          <Button className="w-full" color="light" type="button" onClick={onNewChat}>
            New chat
          </Button>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden pt-3">
          {threadsQuery.isPending ? <p className="m-0">Loading…</p> : null}
          {threadsQuery.isError ? (
            <Alert color="failure" role="status">
              {requestError(threadsQuery.error, "Could not load chats.")}
            </Alert>
          ) : null}
          {loggedIn && threadsQuery.isSuccess && threads.length === 0 ? <p className="m-0">No chats yet.</p> : null}
          <SidebarItems>
            {days.map((group) => (
              <div key={group.day} className="mb-3 min-w-0">
                <DayRule label={group.label} />
                <SidebarItemGroup>
                  {group.threads.map((thread) => (
                    <SidebarItem
                      key={thread.id}
                      {...({
                        as: Link,
                        to: "/chats/$threadId",
                        params: { threadId: thread.id },
                      } as unknown as { href: string })}
                      active={thread.id === threadId}
                      onClick={onSelect}
                    >
                      {threadListLabel(thread)}
                    </SidebarItem>
                  ))}
                </SidebarItemGroup>
              </div>
            ))}
          </SidebarItems>
          <LoadMore
            hasMore={Boolean(threadsQuery.hasNextPage)}
            loading={threadsQuery.isFetchingNextPage}
            onLoadMore={() => void threadsQuery.fetchNextPage()}
          />
        </div>
      </Sidebar>
    </Drawer>
  );
}
