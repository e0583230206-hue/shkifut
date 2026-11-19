import { Component, OnInit } from '@angular/core';
import { AdminService, PrivilegeUser } from '../../../services/admin.service';
import { NbButtonModule, NbCardModule, NbInputModule, NbToastrService, NbIconModule, NbCheckboxModule, NbDialogService } from "@nebular/theme";
import { FormsModule } from '@angular/forms';

import { AuthService } from '../../../services/auth.service';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog/confirm-dialog.component';

type Role = 'admin' | 'moderator' | 'reviewer' | 'writer';

@Component({
  selector: 'app-privileg-dashboard',
  imports: [
    NbCardModule,
    NbButtonModule,
    NbInputModule,
    FormsModule,
    NbIconModule,
    NbCheckboxModule
],
  templateUrl: './privileg-dashboard.component.html',
  styleUrl: './privileg-dashboard.component.scss'
})
export class PrivilegDashboardComponent implements OnInit {

  constructor(
    private adminService: AdminService,
    private tostService: NbToastrService,
    public authService: AuthService,
    private dialogs: NbDialogService,
  ) { }

  /** only the main admin can change staff and save (the template and the server both enforce it) */
  get isOwner(): boolean {
    return !!this.authService.userInfo?.privileges?.['admin'];
  }

  toggleRole(user: PrivilegeUser, role: Role) {
    user.privileges[role] = !user.privileges[role];
  }

  initials(item: PrivilegeUser): string {
    const source = (item.publicName || item.username || item.email || '?').trim();
    return source.charAt(0).toUpperCase();
  }

  privilegeUsersList: PrivilegeUser[] = [];
  addingNewUser: boolean = false;
  newUser: PrivilegeUser = {
    username: '',
    publicName: '',
    email: '',
    privileges: {
      admin: false,
      moderator: false,
      reviewer: false,
      writer: false
    }
  };

  ngOnInit(): void {
    this.adminService.getPrivilegeUsersList()
      .then(list => this.privilegeUsersList = list)
  }

  saveChanges() {
    this.adminService.setPrivilegeUsers(this.privilegeUsersList)
      .then(() => this.tostService.success('', 'השינוים נשמרו בהצלחה!'))
      .catch(() => this.tostService.danger('', 'שגיאה בשמירת השינוים'));
  }

  deleteUser(index: number) {
    const who = this.privilegeUsersList[index]?.publicName || this.privilegeUsersList[index]?.email || 'המשתמש';
    this.dialogs.open(ConfirmDialogComponent, {
      closeOnBackdropClick: true,
      context: {
        title: 'הסרה מהצוות',
        message: `להסיר את ${who} מהצוות? ההרשאות שלו יבוטלו אחרי ששומרים את השינויים.`,
        confirmText: 'הסרה',
        danger: true,
      },
    }).onClose.subscribe((confirmed: boolean) => {
      if (confirmed) this.privilegeUsersList.splice(index, 1);
    });
  }

  saveNewUser() {
    const email = (this.newUser.email || '').trim().toLowerCase();
    if (!email) return;
    // the same person twice would give two conflicting rows for one account
    if (this.privilegeUsersList.some(u => (u.email || '').trim().toLowerCase() === email)) {
      this.tostService.warning('', 'המייל הזה כבר נמצא ברשימת הצוות');
      return;
    }
    this.newUser.email = email;
    this.privilegeUsersList.push(this.newUser);
    this.newUser = this.emptyUser();
    this.addingNewUser = false;
  }

  resetNewUser() {
    this.newUser = this.emptyUser();
    this.addingNewUser = false;
  }

  /** a fresh empty user every time: one shared object would make the next "add" overwrite a user already in the list */
  emptyUser(): PrivilegeUser {
    return { username: '', publicName: '', email: '', privileges: { admin: false, moderator: false, reviewer: false, writer: false } };
  }
}
