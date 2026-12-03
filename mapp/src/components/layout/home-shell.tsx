import { useState } from "react";
import { ChevronLeft, ChevronRight, Home, Maximize2, Minimize2, Moon, Sun } from "lucide-react";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Sidebar, SidebarContent, SidebarGroup, SidebarGroupContent, SidebarHeader,
  SidebarInset, SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarProvider,
  SidebarTrigger, useSidebar,
} from "@/components/ui/sidebar";
import { HomeMain } from "@/components/common/home/home-main";
import { useUser } from "@/contexts/user-context";
import { cn } from "@/lib/utils";

function HomeSidebar({ embedded }: { embedded: boolean }) {
  const { user, getTrustLevelLabel } = useUser();
  const { state, toggleSidebar, setOpenMobile } = useSidebar();
  const name = user.nickname || user.username;

  return (
    <Sidebar collapsible="icon" className={cn("relative border-r border-border/40 px-2", embedded && "h-full")}>
      <Button
        aria-label={state === "expanded" ? "收起侧栏" : "展开侧栏"}
        onClick={toggleSidebar}
        variant="ghost"
        size="icon"
        className={cn(
          "absolute -right-6 z-10 hidden h-4 w-2 text-muted-foreground hover:bg-background md:flex",
          embedded ? "top-6" : "top-1/2",
        )}
      >
        {state === "expanded" ? <ChevronLeft className="size-6" /> : <ChevronRight className="size-6" />}
      </Button>
      <SidebarHeader className="py-4 md:-ml-2">
        <div className="flex h-12 items-center gap-2 px-2 group-data-[collapsible=icon]:ml-2">
          <Avatar className="size-6 shrink-0 rounded">
            <AvatarImage src={user.avatar_url || undefined} alt={name} />
            <AvatarFallback className="rounded bg-muted text-sm">{name.charAt(0).toUpperCase()}</AvatarFallback>
          </Avatar>
          <div className="flex min-w-0 flex-1 flex-col group-data-[collapsible=icon]:hidden">
            <span className="truncate text-xs font-medium">{name}</span>
            <span className="truncate text-[11px] font-medium text-muted-foreground">{getTrustLevelLabel(user.trust_level)}</span>
          </div>
        </div>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup className="py-0">
          <SidebarGroupContent className="py-1">
            <SidebarMenu className="gap-1">
              <SidebarMenuItem>
                <SidebarMenuButton isActive tooltip="首页" aria-current="page" onClick={() => setOpenMobile(false)}>
                  <Home /> <span>首页</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
    </Sidebar>
  );
}

export function HomeShell({ embedded, toggleTheme }: { embedded: boolean; toggleTheme: () => void }) {
  const { user } = useUser();
  const [fullWidth, setFullWidth] = useState(false);
  const contentWidth = fullWidth ? "max-w-full" : "max-w-[1320px]";

  return (
    <SidebarProvider className={embedded ? "min-h-0" : "h-dvh"} style={{ "--header-height": "60px" } as React.CSSProperties}>
      <HomeSidebar embedded={embedded} />
      <SidebarInset className={cn("min-w-0", !embedded && "h-dvh")}>
        <header className="flex h-(--header-height) shrink-0 items-center bg-background px-4 md:px-0">
          <div className="flex w-full items-center gap-2 md:hidden">
            <SidebarTrigger aria-label="打开侧栏" />
            <span className="max-w-[120px] truncate text-sm font-medium">{user.nickname || user.username}</span>
          </div>
          <div className={`mx-auto hidden w-full items-center justify-end gap-1 md:flex md:px-8 lg:px-12 ${contentWidth}`}>
            <Button type="button" variant="ghost" size="icon" className="size-9 text-muted-foreground"
              aria-label="切换全宽" aria-pressed={fullWidth} onClick={() => setFullWidth(value => !value)}>
              {fullWidth ? <Minimize2 className="size-[18px]" /> : <Maximize2 className="size-[18px]" />}
            </Button>
            <Button type="button" variant="ghost" size="icon" className="size-9 text-muted-foreground"
              aria-label="主题切换" onClick={toggleTheme}>
              <Moon className="size-[18px] dark:hidden" />
              <Sun className="hidden size-[18px] dark:block" />
            </Button>
          </div>
        </header>
        <div className={cn(
          "min-w-0 flex-1 bg-background",
          embedded ? "overflow-x-clip" : "hide-scrollbar overflow-y-auto overflow-x-hidden",
        )}>
          <div className={`mx-auto w-full min-w-0 px-4 transition-all duration-300 sm:px-6 md:px-8 lg:px-12 ${contentWidth}`}>
            <HomeMain />
          </div>
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
