import { HiChevronLeft, HiChevronRight } from "react-icons/hi2";

export function SidebarToggle({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  return (
    <button
      type="button"
      aria-label={open ? "Hide chats" : "Show chats"}
      aria-expanded={open}
      onClick={onToggle}
      className={`absolute top-[3.5rem] z-50 flex h-8 w-8 items-center justify-center border border-[#d7d0c4] bg-[#fffdf8] text-[#1c1915] ${
        open ? "left-72 -translate-x-1/2" : "left-1"
      }`}
    >
      {open ? <HiChevronLeft className="h-5 w-5" /> : <HiChevronRight className="h-5 w-5" />}
    </button>
  );
}
