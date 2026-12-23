import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { creditRequest } from "@/lib/services/client";
import type { User } from "@/lib/services/auth/types";

const trustLevels = ["新用户", "基本用户", "成员", "活跃用户", "领导者"];

const UserContext = createContext<{
  user: User;
  loading: boolean;
  refetch: () => Promise<void>;
  getTrustLevelLabel: (level: number) => string;
} | null>(null);

export function UserProvider({ initialUser, avatar, children }: {
  initialUser: User;
  avatar?: string | null;
  children: ReactNode;
}) {
  const [user, setUser] = useState(initialUser);
  const [loading, setLoading] = useState(false);
  const refetch = useCallback(async () => {
    setLoading(true);
    try {
      setUser(await creditRequest<User>("userInfo"));
    } finally {
      setLoading(false);
    }
  }, []);

  return (
    <UserContext.Provider value={{
      user: avatar === undefined ? user : { ...user, avatar_url: avatar ?? "" },
      loading,
      refetch,
      getTrustLevelLabel: level => trustLevels[level] ?? "未知",
    }}>
      {children}
    </UserContext.Provider>
  );
}

export function useUser() {
  const context = useContext(UserContext);
  if (!context) throw new Error("UserProvider is required");
  return context;
}
