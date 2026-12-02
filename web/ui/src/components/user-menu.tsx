import { Link } from "@tanstack/react-router"
import { useRef } from "react"
import { Activity, CloudMoon, LogOut, Monitor, Moon, Settings, Sun, UserRound } from "lucide-react"

import { useTheme } from "@/components/theme-provider"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { logoutPath } from "@/lib/session"
import { parseTheme } from "@/lib/theme"

// UserMenu holds what concerns the reader rather than their money: the theme,
// settings, the system's status, and signing out. The API names no user yet,
// so the circle shows an icon rather than initials.
export function UserMenu() {
  const { theme, setTheme } = useTheme()
  const signOut = useRef<HTMLFormElement>(null)

  return (
    <>
      {/* A form, not a fetch: the gateway answers with a redirect to the
          provider's sign-out, which only a navigation follows. It sits outside
          the menu, which unmounts its items on select, before a submit button
          inside one could fire. */}
      <form ref={signOut} method="post" action={logoutPath} hidden />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="icon" className="rounded-full" aria-label="User menu">
            <UserRound />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-44">
          <DropdownMenuSub>
            <DropdownMenuSubTrigger>
              {/* Driven by the .dark class rather than theme, so "system" shows
                  what the operating system picked. */}
              <Sun className="dark:hidden" />
              <Moon className="hidden dark:block" />
              Theme
            </DropdownMenuSubTrigger>
            <DropdownMenuSubContent>
              <DropdownMenuRadioGroup value={theme} onValueChange={(value) => setTheme(parseTheme(value))}>
                <DropdownMenuRadioItem value="light">
                  <Sun />
                  Light
                </DropdownMenuRadioItem>
                <DropdownMenuRadioItem value="dark">
                  <Moon />
                  Dark
                </DropdownMenuRadioItem>
                <DropdownMenuRadioItem value="mild-dark">
                  <CloudMoon />
                  Mild dark
                </DropdownMenuRadioItem>
                <DropdownMenuRadioItem value="system">
                  <Monitor />
                  System
                </DropdownMenuRadioItem>
              </DropdownMenuRadioGroup>
            </DropdownMenuSubContent>
          </DropdownMenuSub>
          <DropdownMenuSeparator />
          <DropdownMenuItem asChild>
            <Link to="/settings">
              <Settings />
              Settings
            </Link>
          </DropdownMenuItem>
          <DropdownMenuItem asChild>
            <Link to="/status">
              <Activity />
              System status
            </Link>
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => signOut.current?.requestSubmit()}>
            <LogOut />
            Sign out
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  )
}
