import { test, expect, type Page } from '@playwright/test';

async function register(page: Page, name: string, email: string) {
  await page.goto('/register');
  await page.getByLabel('Full name').fill(name);
  await page.getByLabel('University').fill('SLIIT');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('a strong password for testing');
  await page.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByRole('link', { name: 'New project' })).toBeVisible();
}

test('students publish, apply, and collaborate in the same workspace', async ({ browser, page, baseURL }) => {
  const suffix = Date.now().toString(36);
  const title = `Cross-campus coding ${suffix}`;
  await register(page, 'Project Leader', `lead-${suffix}@example.test`);
  await page.getByRole('link', { name: 'New project' }).click();
  await page.getByLabel('Project title').fill(title);
  await page.getByLabel('Description').fill('Build a shared study planner with students from other universities.');
  await page.getByLabel('Category').selectOption('hackathon');
  await page.getByLabel('Skills you need').fill('Go, React');
  await page.getByRole('button', { name: 'Publish project' }).click();
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  const project = page.url();

  const context = await browser.newContext({ baseURL, viewport: { width: 390, height: 844 } });
  const teammate = await context.newPage();
  try {
    await register(teammate, 'Mobile Teammate', `member-${suffix}@example.test`);
    await teammate.getByRole('button', { name: 'Hackathon' }).click();
    await teammate.getByRole('textbox', { name: 'Search projects' }).fill(suffix);
    await teammate.getByRole('button', { name: 'Search', exact: true }).click();
    await teammate.getByRole('link', { name: title }).click();
    await teammate.getByLabel('Application note').fill('I can help build and test the Go API.');
    await teammate.getByRole('button', { name: 'Submit application' }).click();
    await expect(teammate.getByText('Application awaiting review.')).toBeVisible();

    await page.reload();
    await expect(page.getByText('I can help build and test the Go API.')).toBeVisible();
    await page.getByRole('button', { name: 'Accept', exact: true }).click();
    await expect(page.getByText('SLIIT · accepted')).toBeVisible();

    await teammate.goto(project);
    await expect(teammate.getByRole('heading', { name: 'Team workspace' })).toBeVisible();
    await teammate.getByText('Add a task', { exact: true }).click();
    await teammate.getByLabel('Task title').fill('Build a working prototype');
    await teammate.getByLabel('Assignee').selectOption({ label: 'Mobile Teammate' });
    await teammate.getByRole('button', { name: 'Add task' }).click();
    await expect(teammate.getByRole('checkbox', { name: /Build a working prototype/ })).toBeVisible();
    await teammate.getByLabel('Message', { exact: true }).fill('@Nexus status');
    await teammate.getByRole('button', { name: 'Send message' }).click();
    await expect(teammate.getByText(/Team check-in · Open tasks: 1/)).toBeVisible();
    await expect(page.getByText('@Nexus status', { exact: true })).toBeVisible();
    expect(await teammate.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  } finally {
    await context.close();
  }
});
