ALTER TABLE `Certificate` ADD `lastFetchedAt` text;--> statement-breakpoint
ALTER TABLE `ConsumerLog` ADD `acmeAccountId` text;--> statement-breakpoint
ALTER TABLE `Consumer` ADD `allowCidrs` text DEFAULT '[]' NOT NULL;--> statement-breakpoint
CREATE INDEX `Certificate_lastActivity_idx` ON `Certificate` (COALESCE("lastFetchedAt", "createdAt"));--> statement-breakpoint
CREATE INDEX `ConsumerLog_acmeAccountId_idx` ON `ConsumerLog` (`acmeAccountId`);--> statement-breakpoint
CREATE UNIQUE INDEX `Consumer_token_uniq` ON `Consumer` (`token`) WHERE token != '';