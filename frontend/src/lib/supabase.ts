import { createClient } from '@supabase/supabase-js';
import { env } from '$env/dynamic/public';

const supabaseUrl = env.PUBLIC_SUPABASE_URL?.trim() || 'https://placeholder.supabase.co';
const supabasePublishableKey = env.PUBLIC_SUPABASE_PUBLISHABLE_KEY?.trim() || 'placeholder-key';

// Supabase client is used strictly for Auth sessions.
// Never query or mutate core.*, gate.*, or pos.* tables via Supabase SDK.
export const supabase = createClient(supabaseUrl, supabasePublishableKey, {
	auth: {
		persistSession: true,
		autoRefreshToken: true,
		detectSessionInUrl: true
	}
});
